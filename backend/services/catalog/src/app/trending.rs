use crate::domain::{CatalogEntry, CatalogError};

use super::CatalogRepository;

pub async fn get_trending(
    repository: &dyn CatalogRepository,
) -> Result<Vec<CatalogEntry>, CatalogError> {
    repository.trending(6).await
}
