use crate::domain::{CatalogEntry, CatalogError, EntryKind, Pagination};

use super::CatalogRepository;

pub async fn search_catalog(
    repository: &dyn CatalogRepository,
    query: &str,
    raw_kind: Option<&str>,
    page: i64,
    limit: i64,
) -> Result<Vec<CatalogEntry>, CatalogError> {
    let kind = match raw_kind {
        Some(value) => Some(
            EntryKind::parse(value)
                .ok_or_else(|| CatalogError::InvalidInput("kind must be anime or manga".into()))?,
        ),
        None => None,
    };
    if !(1..=10_000).contains(&page) {
        return Err(CatalogError::InvalidInput(
            "page must be between 1 and 10000".into(),
        ));
    }
    let query = query.trim();
    if query.is_empty() {
        return Err(CatalogError::InvalidInput("q is required".into()));
    }

    repository
        .search(query, kind, Pagination::new(page, limit.clamp(1, 50)))
        .await
}

#[cfg(test)]
mod tests {
    use std::sync::{
        atomic::{AtomicBool, Ordering},
        Arc,
    };

    use futures_util::future::BoxFuture;

    use crate::domain::{CatalogEntry, CatalogError, HeroSlide};

    use super::*;

    struct SearchRepo(Arc<AtomicBool>);

    impl CatalogRepository for SearchRepo {
        fn top_anime(&self, _: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
            unreachable!()
        }

        fn trending(&self, _: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
            unreachable!()
        }

        fn top_manga(&self, _: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
            unreachable!()
        }

        fn entry(&self, _: i64) -> BoxFuture<'_, Result<Option<CatalogEntry>, CatalogError>> {
            unreachable!()
        }

        fn entries(&self, _: Vec<i64>) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
            unreachable!()
        }

        fn search<'a>(
            &'a self,
            query: &'a str,
            _: Option<EntryKind>,
            _: Pagination,
        ) -> BoxFuture<'a, Result<Vec<CatalogEntry>, CatalogError>> {
            assert_eq!(query, "frieren");
            self.0.store(true, Ordering::SeqCst);
            Box::pin(std::future::ready(Ok(Vec::new())))
        }

        fn hero_slides(&self) -> BoxFuture<'_, Result<Vec<HeroSlide>, CatalogError>> {
            unreachable!()
        }
    }

    #[tokio::test]
    async fn empty_query_is_rejected_before_repository_call() {
        let called = Arc::new(AtomicBool::new(false));
        let repo = SearchRepo(Arc::clone(&called));
        let error = search_catalog(&repo, "  ", None, 1, 20).await.unwrap_err();

        assert!(matches!(error, CatalogError::InvalidInput(_)));
        assert!(!called.load(Ordering::SeqCst));
    }

    #[tokio::test]
    async fn trims_query_before_repository_call() {
        let called = Arc::new(AtomicBool::new(false));
        let repo = SearchRepo(Arc::clone(&called));
        search_catalog(&repo, "  frieren  ", None, 1, 20)
            .await
            .unwrap();

        assert!(called.load(Ordering::SeqCst));
    }
}
