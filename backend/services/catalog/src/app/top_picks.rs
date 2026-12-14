use crate::domain::{CatalogEntry, CatalogError};

use super::CatalogRepository;

pub async fn get_top_picks(
    repository: &dyn CatalogRepository,
) -> Result<Vec<CatalogEntry>, CatalogError> {
    repository.top_anime(8).await
}
