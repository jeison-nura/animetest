mod app;
mod config;
mod domain;
mod infrastructure;

use std::sync::Arc;

use sea_orm::SqlxPostgresConnector;
use sqlx::postgres::PgPoolOptions;

use crate::config::Config;
use crate::infrastructure::auth_roles::AuthRoles;
use crate::infrastructure::http::{router, AppState};
use crate::infrastructure::nats::consume;
use crate::infrastructure::postgres::PostgresCatalogRepo;

#[tokio::main]
async fn main() {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| "info,tower_http=warn".into()),
        )
        .init();

    let config = Config::from_env();
    if let Err(config::ConfigError(message)) = config.validate() {
        panic!("invalid config: {message}");
    }

    let pool = PgPoolOptions::new()
        .max_connections(10)
        .acquire_timeout(std::time::Duration::from_secs(10))
        .connect(&config.database_url)
        .await
        .expect("database connection failed");

    sqlx::migrate!("./migrations")
        .run(&pool)
        .await
        .expect("migrations failed");

    // SeaORM runs on the pool the migrations used.
    let db = SqlxPostgresConnector::from_sqlx_postgres_pool(pool);

    let repository = Arc::new(PostgresCatalogRepo::new(db));
    let roles = AuthRoles::new(&config.auth_service_url, &config.service_role_token)
        .expect("http client failed");
    let state = AppState {
        repository: repository.clone(),
        store: repository.clone(),
        availability: repository.clone(),
        roles: Arc::new(roles),
    };

    tokio::spawn(consume(config.nats_url.clone(), repository));

    let address = format!("0.0.0.0:{}", config.port);
    tracing::info!("catalog listening on {address}");
    let listener = tokio::net::TcpListener::bind(&address)
        .await
        .expect("failed to bind");
    axum::serve(listener, router(state))
        .await
        .expect("server failed");
}
