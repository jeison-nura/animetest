#[derive(Debug)]
pub enum CatalogError {
    NotFound,
    InvalidInput(String),
    Persistence(String),
}
