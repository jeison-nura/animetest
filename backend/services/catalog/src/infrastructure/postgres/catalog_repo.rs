use std::collections::HashMap;

use futures_util::future::BoxFuture;
use sea_orm::sea_query::{extension::postgres::PgExpr, Expr, OnConflict};
use sea_orm::{
    ActiveModelTrait, ActiveValue::NotSet, ActiveValue::Set, ColumnTrait, ConnectionTrait,
    DatabaseConnection, DbBackend, EntityTrait, QueryFilter, QueryOrder, QuerySelect, SqlErr,
    Statement, TransactionTrait,
};

use crate::app::{AvailabilityStore, CatalogRepository, EntryStore, SourceChange};
use crate::domain::{
    CatalogEntry, CatalogError, EntryInput, EntryKind, HeroSlide, Pagination, Palette,
};
use crate::infrastructure::postgres::entities::{entries, entry_genres, genres, hero_slides};

pub struct PostgresCatalogRepo {
    db: DatabaseConnection,
}

impl PostgresCatalogRepo {
    pub fn new(db: DatabaseConnection) -> Self {
        Self { db }
    }

    async fn list_entries(
        &self,
        kind: EntryKind,
        trending: bool,
        limit: i64,
    ) -> Result<Vec<CatalogEntry>, CatalogError> {
        let mut query = entries::Entity::find().filter(entries::Column::Kind.eq(kind.as_str()));
        if trending {
            query = query
                .order_by_desc(entries::Column::Year)
                .order_by_desc(entries::Column::Rating);
        } else {
            query = query.order_by_desc(entries::Column::Rating);
        }

        let rows = query
            .limit(limit.max(0) as u64)
            .all(&self.db)
            .await
            .map_err(persistence_error)?;
        let genres_by_entry = self
            .genres_by_entries(&rows.iter().map(|row| row.id).collect::<Vec<_>>())
            .await?;

        rows.into_iter()
            .map(|row| to_domain_entry(row, &genres_by_entry))
            .collect()
    }

    async fn genres_by_entries(
        &self,
        entry_ids: &[i64],
    ) -> Result<HashMap<i64, Vec<String>>, CatalogError> {
        if entry_ids.is_empty() {
            return Ok(HashMap::new());
        }

        let links = entry_genres::Entity::find()
            .filter(entry_genres::Column::EntryId.is_in(entry_ids.to_vec()))
            .all(&self.db)
            .await
            .map_err(persistence_error)?;
        if links.is_empty() {
            return Ok(HashMap::new());
        }

        let genre_ids = links.iter().map(|link| link.genre_id).collect::<Vec<_>>();
        let genre_rows = genres::Entity::find()
            .filter(genres::Column::Id.is_in(genre_ids))
            .all(&self.db)
            .await
            .map_err(persistence_error)?;
        let names_by_id = genre_rows
            .into_iter()
            .map(|genre| (genre.id, genre.name))
            .collect::<HashMap<_, _>>();

        let mut result: HashMap<i64, Vec<String>> = HashMap::new();
        for link in links {
            if let Some(name) = names_by_id.get(&link.genre_id) {
                result.entry(link.entry_id).or_default().push(name.clone());
            }
        }
        for names in result.values_mut() {
            names.sort();
        }
        Ok(result)
    }
}

impl CatalogRepository for PostgresCatalogRepo {
    fn top_anime(&self, limit: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
        Box::pin(self.list_entries(EntryKind::Anime, false, limit))
    }

    fn trending(&self, limit: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
        Box::pin(self.list_entries(EntryKind::Anime, true, limit))
    }

    fn top_manga(&self, limit: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
        Box::pin(self.list_entries(EntryKind::Manga, false, limit))
    }

    fn entry(&self, id: i64) -> BoxFuture<'_, Result<Option<CatalogEntry>, CatalogError>> {
        Box::pin(async move {
            let Some(row) = entries::Entity::find_by_id(id)
                .one(&self.db)
                .await
                .map_err(persistence_error)?
            else {
                return Ok(None);
            };

            let genres_by_entry = self.genres_by_entries(&[id]).await?;
            Ok(Some(to_domain_entry(row, &genres_by_entry)?))
        })
    }

    fn entries(&self, ids: Vec<i64>) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>> {
        Box::pin(async move {
            let rows = entries::Entity::find()
                .filter(entries::Column::Id.is_in(ids.clone()))
                .all(&self.db)
                .await
                .map_err(persistence_error)?;
            let genres_by_entry = self.genres_by_entries(&ids).await?;
            rows.into_iter()
                .map(|row| to_domain_entry(row, &genres_by_entry))
                .collect()
        })
    }

    fn search<'a>(
        &'a self,
        query: &'a str,
        kind: Option<EntryKind>,
        pagination: Pagination,
    ) -> BoxFuture<'a, Result<Vec<CatalogEntry>, CatalogError>> {
        Box::pin(async move {
            let mut select = entries::Entity::find()
                .filter(Expr::col(entries::Column::Title).ilike(format!("%{query}%")))
                .order_by_desc(entries::Column::Rating)
                .offset(pagination.offset.max(0) as u64)
                .limit(pagination.limit.clamp(1, 50) as u64);
            if let Some(kind) = kind {
                select = select.filter(entries::Column::Kind.eq(kind.as_str()));
            }

            let rows = select.all(&self.db).await.map_err(persistence_error)?;
            let ids = rows.iter().map(|row| row.id).collect::<Vec<_>>();
            let genres_by_entry = self.genres_by_entries(&ids).await?;
            rows.into_iter()
                .map(|row| to_domain_entry(row, &genres_by_entry))
                .collect()
        })
    }

    fn hero_slides(&self) -> BoxFuture<'_, Result<Vec<HeroSlide>, CatalogError>> {
        Box::pin(async move {
            let slide_rows = hero_slides::Entity::find()
                .order_by_asc(hero_slides::Column::Position)
                .all(&self.db)
                .await
                .map_err(persistence_error)?;
            let entry_ids = slide_rows
                .iter()
                .map(|slide| slide.entry_id)
                .collect::<Vec<_>>();
            let entry_rows = entries::Entity::find()
                .filter(entries::Column::Id.is_in(entry_ids.clone()))
                .all(&self.db)
                .await
                .map_err(persistence_error)?;
            let entries_by_id = entry_rows
                .into_iter()
                .map(|entry| (entry.id, entry))
                .collect::<HashMap<_, _>>();
            let genres_by_entry = self.genres_by_entries(&entry_ids).await?;

            slide_rows
                .into_iter()
                .map(|slide| {
                    let entry = entries_by_id.get(&slide.entry_id).ok_or_else(|| {
                        CatalogError::Persistence(format!(
                            "hero slide {} references missing entry {}",
                            slide.id, slide.entry_id
                        ))
                    })?;
                    let rating = entry.rating.to_string();
                    let palette = serde_json::from_value::<Palette>(slide.palette)
                        .map_err(|error| CatalogError::Persistence(error.to_string()))?;
                    Ok(HeroSlide {
                        id: slide.id,
                        catalog_id: slide.entry_id,
                        title: entry.title.clone(),
                        subtitle: slide.subtitle,
                        description: slide.description,
                        genres: genres_by_entry
                            .get(&slide.entry_id)
                            .cloned()
                            .unwrap_or_default(),
                        rating,
                        episodes: entry.episode_count.unwrap_or_default(),
                        palette,
                    })
                })
                .collect()
        })
    }
}

impl PostgresCatalogRepo {
    async fn write(&self, id: Option<i64>, input: EntryInput) -> Result<i64, CatalogError> {
        let transaction = self.db.begin().await.map_err(persistence_error)?;
        let row = entries::ActiveModel {
            id: id.map_or(NotSet, Set),
            kind: Set(input.kind.as_str().to_owned()),
            slug: Set(input.slug),
            title: Set(input.title),
            description: Set(input.description),
            year: Set(input.year),
            rating: Set(input.rating),
            episode_count: Set(input.episodes),
            chapter_count: Set(input.chapters),
            color: Set(input.color),
            is_new: Set(input.is_new),
            related_id: Set(input.related_id),
        };
        let saved = match id {
            Some(_) => row.update(&transaction).await,
            None => row.insert(&transaction).await,
        };
        // The slug is the only unique column a caller controls.
        let id = saved
            .map_err(|error| match (error.sql_err(), error) {
                (Some(SqlErr::UniqueConstraintViolation(_)), _) => {
                    CatalogError::Conflict("slug is already used".into())
                }
                (_, sea_orm::DbErr::RecordNotUpdated) => CatalogError::NotFound,
                (_, error) => persistence_error(error),
            })?
            .id;

        entry_genres::Entity::delete_many()
            .filter(entry_genres::Column::EntryId.eq(id))
            .exec(&transaction)
            .await
            .map_err(persistence_error)?;
        if !input.genres.is_empty() {
            let new_genres = input.genres.iter().map(|name| genres::ActiveModel {
                id: NotSet,
                name: Set(name.clone()),
            });
            genres::Entity::insert_many(new_genres)
                .on_conflict(
                    OnConflict::column(genres::Column::Name)
                        .do_nothing()
                        .to_owned(),
                )
                .exec_without_returning(&transaction)
                .await
                .map_err(persistence_error)?;
            let links = genres::Entity::find()
                .filter(genres::Column::Name.is_in(input.genres))
                .all(&transaction)
                .await
                .map_err(persistence_error)?
                .into_iter()
                .map(|genre| entry_genres::ActiveModel {
                    entry_id: Set(id),
                    genre_id: Set(genre.id),
                });
            entry_genres::Entity::insert_many(links)
                .exec_without_returning(&transaction)
                .await
                .map_err(persistence_error)?;
        }

        transaction.commit().await.map_err(persistence_error)?;
        Ok(id)
    }
}

impl EntryStore for PostgresCatalogRepo {
    fn find(&self, id: i64) -> BoxFuture<'_, Result<Option<CatalogEntry>, CatalogError>> {
        CatalogRepository::entry(self, id)
    }

    fn save(&self, id: Option<i64>, input: EntryInput) -> BoxFuture<'_, Result<i64, CatalogError>> {
        Box::pin(self.write(id, input))
    }
}

impl AvailabilityStore for PostgresCatalogRepo {
    fn apply(&self, change: SourceChange) -> BoxFuture<'_, Result<(), CatalogError>> {
        const SQL: &str = "
            INSERT INTO source_availability AS a (source_id, entry_id, kind, number, available, version)
            VALUES ($1, $2, $3, $4, $5, $6)
            ON CONFLICT (source_id) DO UPDATE
            SET entry_id = EXCLUDED.entry_id, kind = EXCLUDED.kind, number = EXCLUDED.number,
                available = EXCLUDED.available, version = EXCLUDED.version
            WHERE a.version < EXCLUDED.version";

        Box::pin(async move {
            let statement = Statement::from_sql_and_values(
                DbBackend::Postgres,
                SQL,
                [
                    change.source_id.into(),
                    change.entry_id.into(),
                    change.kind.into(),
                    change.number.into(),
                    change.available.into(),
                    change.version.into(),
                ],
            );
            self.db
                .execute(statement)
                .await
                .map_err(persistence_error)?;
            Ok(())
        })
    }

    fn numbers(&self, entry_id: i64) -> BoxFuture<'_, Result<Vec<f64>, CatalogError>> {
        // Content does not check that a chapter belongs to a manga, so the kind is checked here.
        const SQL: &str = "
            SELECT DISTINCT a.number FROM source_availability a
            JOIN entries e ON e.id = a.entry_id
                AND a.kind = CASE e.kind WHEN 'anime' THEN 'episode' ELSE 'chapter' END
            WHERE a.entry_id = $1 AND a.available
            ORDER BY a.number";

        Box::pin(async move {
            let statement =
                Statement::from_sql_and_values(DbBackend::Postgres, SQL, [entry_id.into()]);
            self.db
                .query_all(statement)
                .await
                .map_err(persistence_error)?
                .iter()
                .map(|row| row.try_get::<f64>("", "number").map_err(persistence_error))
                .collect()
        })
    }
}

fn to_domain_entry(
    row: entries::Model,
    genres_by_entry: &HashMap<i64, Vec<String>>,
) -> Result<CatalogEntry, CatalogError> {
    let kind = EntryKind::parse(&row.kind)
        .ok_or_else(|| CatalogError::InvalidInput(format!("invalid entry kind: {}", row.kind)))?;
    Ok(CatalogEntry {
        id: row.id,
        kind,
        slug: row.slug,
        title: row.title,
        description: row.description,
        year: row.year,
        rating: row.rating,
        episode_count: row.episode_count,
        chapter_count: row.chapter_count,
        color: row.color,
        is_new: row.is_new,
        related_id: row.related_id,
        genres: genres_by_entry.get(&row.id).cloned().unwrap_or_default(),
    })
}

fn persistence_error(error: sea_orm::DbErr) -> CatalogError {
    CatalogError::Persistence(error.to_string())
}

#[cfg(test)]
mod tests {
    use rust_decimal::Decimal;

    use super::*;

    #[test]
    fn maps_persistence_model_to_domain_without_exposing_orm_types() {
        let mut genres_by_entry = HashMap::new();
        genres_by_entry.insert(42, vec!["Fantasy".to_owned(), "Adventure".to_owned()]);
        let model = entries::Model {
            id: 42,
            kind: "anime".to_owned(),
            slug: "frieren".to_owned(),
            title: "Frieren".to_owned(),
            description: Some("A journey after the adventure".to_owned()),
            year: 2023,
            rating: Decimal::new(91, 1),
            episode_count: Some(28),
            chapter_count: None,
            color: "#123456".to_owned(),
            is_new: true,
            related_id: None,
        };

        let entry = to_domain_entry(model, &genres_by_entry).unwrap();

        assert_eq!(entry.id, 42);
        assert_eq!(entry.kind, EntryKind::Anime);
        assert_eq!(entry.rating, Decimal::new(91, 1));
        assert_eq!(
            entry.genres,
            vec!["Fantasy".to_owned(), "Adventure".to_owned()]
        );
    }

    #[test]
    fn rejects_unknown_kind_from_database() {
        let model = entries::Model {
            id: 1,
            kind: "unknown".to_owned(),
            slug: "invalid".to_owned(),
            title: "Invalid".to_owned(),
            description: None,
            year: 2026,
            rating: Decimal::ZERO,
            episode_count: None,
            chapter_count: None,
            color: "#000000".to_owned(),
            is_new: false,
            related_id: None,
        };

        assert!(matches!(
            to_domain_entry(model, &HashMap::new()),
            Err(CatalogError::InvalidInput(_))
        ));
    }

    // Runs against an empty database: CATALOG_TEST_DATABASE_URL=postgres://...
    #[tokio::test]
    async fn saves_entries_with_their_genres() {
        let Ok(url) = std::env::var("CATALOG_TEST_DATABASE_URL") else {
            return;
        };
        if url.is_empty() {
            return;
        }
        let pool = sqlx::postgres::PgPool::connect(&url).await.unwrap();
        sqlx::migrate!("./migrations").run(&pool).await.unwrap();
        let repo = PostgresCatalogRepo::new(
            sea_orm::SqlxPostgresConnector::from_sqlx_postgres_pool(pool),
        );

        let slug = format!(
            "test-{}",
            std::time::UNIX_EPOCH.elapsed().unwrap().as_nanos()
        );
        let mut input: EntryInput = serde_json::from_value(serde_json::json!({
            "kind": "anime", "slug": slug, "title": "Test", "year": 2024, "rating": 8.5,
            "episodes": 12, "color": "#123456", "genres": ["Action", "Brand New Genre"]
        }))
        .unwrap();

        let id = repo.save(None, input.clone()).await.unwrap();
        let entry = repo.find(id).await.unwrap().unwrap();
        assert_eq!(entry.genres, vec!["Action", "Brand New Genre"]);
        assert!(matches!(
            repo.save(None, input.clone()).await,
            Err(CatalogError::Conflict(_))
        ));

        input.title = "Renamed".into();
        input.genres = vec!["Drama".into()];
        repo.save(Some(id), input.clone()).await.unwrap();
        let entry = repo.find(id).await.unwrap().unwrap();
        assert_eq!(
            (entry.title.as_str(), entry.genres),
            ("Renamed", vec!["Drama".to_owned()])
        );

        input.slug.push_str("-gone");
        assert!(matches!(
            repo.save(Some(-1), input).await,
            Err(CatalogError::NotFound)
        ));
    }
}
