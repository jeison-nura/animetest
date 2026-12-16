use std::time::Duration;

use futures_util::future::BoxFuture;

use crate::app::RoleChecker;
use crate::domain::CatalogError;

/// Asks Auth whether a user holds the admin role.
pub struct AuthRoles {
    client: reqwest::Client,
    endpoint: String,
    token: String,
}

impl AuthRoles {
    pub fn new(base_url: &str, token: &str) -> Result<Self, reqwest::Error> {
        Ok(Self {
            client: reqwest::Client::builder()
                .timeout(Duration::from_secs(3))
                .build()?,
            endpoint: format!("{}/internal/roles/check", base_url.trim_end_matches('/')),
            token: token.to_owned(),
        })
    }

    async fn check(&self, user_id: &str) -> Result<bool, reqwest::Error> {
        #[derive(serde::Deserialize)]
        struct Answer {
            allowed: bool,
        }

        let answer: Answer = self
            .client
            .post(&self.endpoint)
            .bearer_auth(&self.token)
            .json(&serde_json::json!({ "userId": user_id, "role": "admin" }))
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        Ok(answer.allowed)
    }
}

impl RoleChecker for AuthRoles {
    fn is_admin<'a>(&'a self, user_id: &'a str) -> BoxFuture<'a, Result<bool, CatalogError>> {
        Box::pin(async move {
            self.check(user_id)
                .await
                .map_err(|error| CatalogError::Unavailable(error.to_string()))
        })
    }
}

#[cfg(test)]
mod tests {
    use axum::{http::HeaderMap, http::StatusCode, routing::post, Json, Router};

    use super::*;

    // Speaks the contract of services/auth/internal/infrastructure/http/roles.go.
    #[tokio::test]
    async fn follows_the_auth_contract_and_fails_closed() {
        let auth = Router::new().route(
            "/internal/roles/check",
            post(
                |headers: HeaderMap, Json(body): Json<serde_json::Value>| async move {
                    if headers["authorization"] != "Bearer secret" {
                        return Err(StatusCode::UNAUTHORIZED);
                    }
                    assert_eq!(body["role"], "admin");
                    Ok(Json(
                        serde_json::json!({ "allowed": body["userId"] == "boss" }),
                    ))
                },
            ),
        );
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let url = format!("http://{}/", listener.local_addr().unwrap());
        tokio::spawn(async move { axum::serve(listener, auth).await.unwrap() });

        let roles = AuthRoles::new(&url, "secret").unwrap();
        assert!(roles.is_admin("boss").await.unwrap());
        assert!(!roles.is_admin("reader").await.unwrap());

        let wrong = AuthRoles::new(&url, "other").unwrap();
        assert!(matches!(
            wrong.is_admin("boss").await,
            Err(CatalogError::Unavailable(_))
        ));
    }
}
