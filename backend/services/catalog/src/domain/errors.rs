#[derive(Debug)]
pub enum CatalogError {
    NotFound,
    InvalidInput(String),
    Persistence(String),
    Forbidden,
    Conflict(String),
    /// A dependency needed to decide is down.
    Unavailable(String),
}
