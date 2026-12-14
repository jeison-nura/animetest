use crate::domain::{CatalogEntry, CatalogError};

use super::CatalogRepository;

pub async fn get_entry(
    repository: &dyn CatalogRepository,
    id: i64,
) -> Result<CatalogEntry, CatalogError> {
    repository.entry(id).await?.ok_or(CatalogError::NotFound)
}
