use futures_util::future::BoxFuture;

use crate::domain::{CatalogEntry, CatalogError, EntryInput};

/// Writes of the catalog, apart from the public read port.
pub trait EntryStore: Send + Sync {
    fn find(&self, id: i64) -> BoxFuture<'_, Result<Option<CatalogEntry>, CatalogError>>;
    /// Creates when `id` is `None`, replaces otherwise. Returns the entry id.
    fn save(&self, id: Option<i64>, input: EntryInput) -> BoxFuture<'_, Result<i64, CatalogError>>;
}

pub trait RoleChecker: Send + Sync {
    fn is_admin<'a>(&'a self, user_id: &'a str) -> BoxFuture<'a, Result<bool, CatalogError>>;
}

pub async fn save_entry(
    roles: &dyn RoleChecker,
    store: &dyn EntryStore,
    user_id: &str,
    id: Option<i64>,
    input: EntryInput,
) -> Result<CatalogEntry, CatalogError> {
    if user_id.is_empty() || !roles.is_admin(user_id).await? {
        return Err(CatalogError::Forbidden);
    }
    let input = input.validated()?;
    let invalid = |message: &str| Err(CatalogError::InvalidInput(message.into()));

    if let Some(related) = input.related_id {
        if Some(related) == id || store.find(related).await?.is_none() {
            return invalid("relatedId must be another existing entry");
        }
    }
    if let Some(id) = id {
        let current = store.find(id).await?.ok_or(CatalogError::NotFound)?;
        // Sources and progress point at this id as anime or as manga.
        if current.kind != input.kind {
            return invalid("kind cannot change");
        }
    }

    let id = store.save(id, input).await?;
    store.find(id).await?.ok_or(CatalogError::NotFound)
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;

    use futures_util::future::BoxFuture;

    use crate::domain::{CatalogEntry, CatalogError, EntryInput, EntryKind};

    use super::*;

    fn input(kind: EntryKind) -> EntryInput {
        serde_json::from_value(serde_json::json!({
            "kind": kind.as_str(), "slug": "frieren", "title": " Frieren ", "year": 2023,
            "rating": 9.1, "color": "#0c4a6e", "genres": ["Fantasy", "Fantasy"],
            (if kind == EntryKind::Anime { "episodes" } else { "chapters" }): 28
        }))
        .unwrap()
    }

    fn stored(id: i64, kind: EntryKind) -> CatalogEntry {
        CatalogEntry {
            id,
            kind,
            slug: "s".into(),
            title: "t".into(),
            description: None,
            year: 2000,
            rating: rust_decimal::Decimal::ZERO,
            episode_count: None,
            chapter_count: None,
            color: "#000000".into(),
            is_new: false,
            related_id: None,
            genres: vec![],
        }
    }

    // Holds entry 1, an anime. Records every write.
    #[derive(Default)]
    struct Store(Mutex<Vec<(Option<i64>, EntryInput)>>);

    impl EntryStore for Store {
        fn find(&self, id: i64) -> BoxFuture<'_, Result<Option<CatalogEntry>, CatalogError>> {
            let found = (id <= 2).then(|| stored(id, EntryKind::Anime));
            Box::pin(std::future::ready(Ok(found)))
        }

        fn save(
            &self,
            id: Option<i64>,
            input: EntryInput,
        ) -> BoxFuture<'_, Result<i64, CatalogError>> {
            self.0.lock().unwrap().push((id, input));
            Box::pin(std::future::ready(Ok(id.unwrap_or(2))))
        }
    }

    struct Roles(Result<bool, ()>);

    impl RoleChecker for Roles {
        fn is_admin<'a>(&'a self, _: &'a str) -> BoxFuture<'a, Result<bool, CatalogError>> {
            let answer = self
                .0
                .map_err(|()| CatalogError::Unavailable("auth down".into()));
            Box::pin(std::future::ready(answer))
        }
    }

    const ADMIN: Roles = Roles(Ok(true));

    #[tokio::test]
    async fn only_admins_write() {
        let store = Store::default();
        for (roles, user) in [(Roles(Ok(false)), "u1"), (ADMIN, "")] {
            let result = save_entry(&roles, &store, user, None, input(EntryKind::Anime)).await;
            assert!(matches!(result, Err(CatalogError::Forbidden)));
        }
        // An outage never grants access.
        let result = save_entry(&Roles(Err(())), &store, "u1", None, input(EntryKind::Anime)).await;
        assert!(matches!(result, Err(CatalogError::Unavailable(_))));
        assert!(store.0.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn creates_a_cleaned_entry() {
        let store = Store::default();
        save_entry(&ADMIN, &store, "u1", None, input(EntryKind::Manga))
            .await
            .unwrap();

        let writes = store.0.lock().unwrap();
        assert_eq!(writes[0].0, None);
        assert_eq!(writes[0].1.title, "Frieren");
        assert_eq!(writes[0].1.genres, vec!["Fantasy"]);
    }

    #[tokio::test]
    async fn rejects_invalid_fields_before_writing() {
        let store = Store::default();
        let breakers: [fn(&mut EntryInput); 11] = [
            |e| e.slug = "Con Espacios".into(),
            |e| e.title = "   ".into(),
            |e| e.year = 1800,
            |e| e.rating = rust_decimal::Decimal::new(101, 1),
            |e| e.rating = rust_decimal::Decimal::new(915, 2),
            |e| e.color = "red;background:url(x)".into(),
            |e| e.episodes = None,
            |e| e.episodes = Some(0),
            |e| e.chapters = Some(3),
            |e| e.genres = vec![" ".into()],
            |e| e.related_id = Some(99),
        ];
        for (number, breaker) in breakers.iter().enumerate() {
            let mut entry = input(EntryKind::Anime);
            breaker(&mut entry);
            let result = save_entry(&ADMIN, &store, "u1", None, entry).await;
            assert!(
                matches!(result, Err(CatalogError::InvalidInput(_))),
                "case {number}"
            );
        }
        assert!(store.0.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn an_edit_keeps_the_kind_and_needs_an_existing_entry() {
        let store = Store::default();
        let edit = |id, kind| save_entry(&ADMIN, &store, "u1", Some(id), input(kind));

        assert!(matches!(
            edit(9, EntryKind::Anime).await,
            Err(CatalogError::NotFound)
        ));
        assert!(matches!(
            edit(1, EntryKind::Manga).await,
            Err(CatalogError::InvalidInput(_))
        ));
        let mut own = input(EntryKind::Anime);
        own.related_id = Some(1);
        assert!(save_entry(&ADMIN, &store, "u1", Some(1), own)
            .await
            .is_err());

        edit(1, EntryKind::Anime).await.unwrap();
        assert_eq!(store.0.lock().unwrap().len(), 1);
    }
}
