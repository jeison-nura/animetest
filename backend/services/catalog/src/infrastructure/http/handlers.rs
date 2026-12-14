use axum::{
    extract::{Path, Query, State},
    http::{HeaderMap, StatusCode},
    Json,
};

use std::sync::Arc;

use crate::app::{AvailabilityStore, CatalogRepository, EntryStore, RoleChecker};
use crate::domain::{CatalogEntry, EntryInput, HeroSlide};
use crate::infrastructure::http::errors::ApiError;

#[derive(Clone)]
pub struct AppState {
    pub repository: Arc<dyn CatalogRepository>,
    pub store: Arc<dyn EntryStore>,
    pub roles: Arc<dyn RoleChecker>,
    pub availability: Arc<dyn AvailabilityStore>,
}

#[derive(serde::Serialize)]
pub struct Availability {
    pub numbers: Vec<f64>,
}

pub async fn available(
    State(state): State<AppState>,
    Path(id): Path<i64>,
) -> Result<Json<Availability>, ApiError> {
    crate::app::get_entry(state.repository.as_ref(), id).await?;
    Ok(Json(Availability {
        numbers: state.availability.numbers(id).await?,
    }))
}

// The gateway sets this from the verified token and drops any client copy.
fn user_id(headers: &HeaderMap) -> &str {
    headers
        .get("x-user-id")
        .and_then(|value| value.to_str().ok())
        .unwrap_or_default()
}

pub async fn create_entry(
    State(state): State<AppState>,
    headers: HeaderMap,
    Json(input): Json<EntryInput>,
) -> Result<(StatusCode, Json<CatalogEntry>), ApiError> {
    let (roles, store) = (state.roles.as_ref(), state.store.as_ref());
    let entry = crate::app::save_entry(roles, store, user_id(&headers), None, input).await?;
    Ok((StatusCode::CREATED, Json(entry)))
}

pub async fn update_entry(
    State(state): State<AppState>,
    Path(id): Path<i64>,
    headers: HeaderMap,
    Json(input): Json<EntryInput>,
) -> Result<Json<CatalogEntry>, ApiError> {
    let (roles, store) = (state.roles.as_ref(), state.store.as_ref());
    Ok(Json(
        crate::app::save_entry(roles, store, user_id(&headers), Some(id), input).await?,
    ))
}

#[derive(serde::Deserialize)]
pub struct SearchQuery {
    pub q: String,
    pub kind: Option<String>,
    #[serde(default = "default_page")]
    pub page: i64,
    #[serde(default = "default_limit")]
    pub limit: i64,
}

fn default_page() -> i64 {
    1
}

fn default_limit() -> i64 {
    20
}

pub async fn hero_slides(State(state): State<AppState>) -> Result<Json<Vec<HeroSlide>>, ApiError> {
    Ok(Json(
        crate::app::get_hero_slides(state.repository.as_ref()).await?,
    ))
}

pub async fn top_picks(State(state): State<AppState>) -> Result<Json<Vec<CatalogEntry>>, ApiError> {
    Ok(Json(
        crate::app::get_top_picks(state.repository.as_ref()).await?,
    ))
}

pub async fn trending(State(state): State<AppState>) -> Result<Json<Vec<CatalogEntry>>, ApiError> {
    Ok(Json(
        crate::app::get_trending(state.repository.as_ref()).await?,
    ))
}

pub async fn top_manga(State(state): State<AppState>) -> Result<Json<Vec<CatalogEntry>>, ApiError> {
    Ok(Json(
        crate::app::get_top_manga(state.repository.as_ref()).await?,
    ))
}

pub async fn entry(
    State(state): State<AppState>,
    Path(id): Path<i64>,
) -> Result<Json<CatalogEntry>, ApiError> {
    Ok(Json(
        crate::app::get_entry(state.repository.as_ref(), id).await?,
    ))
}

#[derive(serde::Deserialize)]
pub struct EntriesQuery {
    pub ids: String,
}

pub async fn entries(
    State(state): State<AppState>,
    Query(query): Query<EntriesQuery>,
) -> Result<Json<Vec<CatalogEntry>>, ApiError> {
    Ok(Json(
        crate::app::get_entries(state.repository.as_ref(), &query.ids).await?,
    ))
}

pub async fn search(
    State(state): State<AppState>,
    Query(query): Query<SearchQuery>,
) -> Result<Json<Vec<CatalogEntry>>, ApiError> {
    Ok(Json(
        crate::app::search_catalog(
            state.repository.as_ref(),
            &query.q,
            query.kind.as_deref(),
            query.page,
            query.limit,
        )
        .await?,
    ))
}
