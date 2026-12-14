use axum::{
    extract::{Path, Query, State},
    Json,
};

use std::sync::Arc;

use crate::app::CatalogRepository;
use crate::domain::{CatalogEntry, HeroSlide};
use crate::infrastructure::http::errors::ApiError;

#[derive(Clone)]
pub struct AppState {
    pub repository: Arc<dyn CatalogRepository>,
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
