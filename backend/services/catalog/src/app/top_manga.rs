use crate::domain::{CatalogEntry, CatalogError};

use super::CatalogRepository;

pub async fn get_top_manga(
    repository: &dyn CatalogRepository,
) -> Result<Vec<CatalogEntry>, CatalogError> {
    repository.top_manga(6).await
}
