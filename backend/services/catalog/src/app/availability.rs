use futures_util::future::BoxFuture;

use crate::domain::CatalogError;

/// One source becoming visible or hidden, as Content announced it.
#[derive(Debug, Clone)]
pub struct SourceChange {
    pub source_id: i64,
    pub entry_id: i64,
    /// `episode` or `chapter`.
    pub kind: String,
    pub number: f64,
    pub available: bool,
    pub version: i64,
}

pub trait AvailabilityStore: Send + Sync {
    /// Ignores a change that is not newer than the one stored for that source.
    fn apply(&self, change: SourceChange) -> BoxFuture<'_, Result<(), CatalogError>>;
    /// Episodes or chapters of the entry that have at least one visible source.
    fn numbers(&self, entry_id: i64) -> BoxFuture<'_, Result<Vec<f64>, CatalogError>>;
}
