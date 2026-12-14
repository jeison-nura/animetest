use crate::domain::{CatalogError, HeroSlide};

use super::CatalogRepository;

pub async fn get_hero_slides(
    repository: &dyn CatalogRepository,
) -> Result<Vec<HeroSlide>, CatalogError> {
    repository.hero_slides().await
}
