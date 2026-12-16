mod admin;
mod availability;
mod entry;
mod hero_slides;
mod search;
mod top_manga;
mod top_picks;
mod trending;

use crate::domain::{CatalogEntry, CatalogError, EntryKind, HeroSlide, Pagination};
use futures_util::future::BoxFuture;

pub use admin::{save_entry, EntryStore, RoleChecker};
pub use availability::{AvailabilityStore, SourceChange};
pub use entry::{get_entries, get_entry};
pub use hero_slides::get_hero_slides;
pub use search::search_catalog;
pub use top_manga::get_top_manga;
pub use top_picks::get_top_picks;
pub use trending::get_trending;

/// Persistence port used by the catalog use cases.
pub trait CatalogRepository: Send + Sync {
    fn top_anime(&self, limit: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>>;
    fn trending(&self, limit: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>>;
    fn top_manga(&self, limit: i64) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>>;
    fn entry(&self, id: i64) -> BoxFuture<'_, Result<Option<CatalogEntry>, CatalogError>>;
    fn entries(&self, ids: Vec<i64>) -> BoxFuture<'_, Result<Vec<CatalogEntry>, CatalogError>>;
    fn search<'a>(
        &'a self,
        query: &'a str,
        kind: Option<EntryKind>,
        pagination: Pagination,
    ) -> BoxFuture<'a, Result<Vec<CatalogEntry>, CatalogError>>;
    fn hero_slides(&self) -> BoxFuture<'_, Result<Vec<HeroSlide>, CatalogError>>;
}
