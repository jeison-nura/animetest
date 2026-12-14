use std::env;

#[derive(Debug, Clone)]
pub struct Config {
    pub port: u16,
    pub database_url: String,
    pub auth_service_url: String,
    pub service_role_token: String,
    pub nats_url: String,
}

#[derive(Debug)]
pub struct ConfigError(pub String);

impl Config {
    pub fn from_env() -> Self {
        Self {
            port: env::var("PORT")
                .ok()
                .and_then(|port| port.parse().ok())
                .unwrap_or(8082),
            database_url: env::var("DATABASE_URL").unwrap_or_default(),
            auth_service_url: env::var("AUTH_SERVICE_URL").unwrap_or_default(),
            service_role_token: env::var("SERVICE_ROLE_TOKEN").unwrap_or_default(),
            nats_url: env::var("NATS_URL").unwrap_or_default(),
        }
    }

    pub fn validate(&self) -> Result<(), ConfigError> {
        if self.port == 0 {
            return Err(ConfigError("PORT must be positive".into()));
        }
        if self.database_url.is_empty() {
            return Err(ConfigError("DATABASE_URL is required".into()));
        }
        if self.auth_service_url.is_empty() || self.service_role_token.is_empty() {
            return Err(ConfigError(
                "AUTH_SERVICE_URL and SERVICE_ROLE_TOKEN are required".into(),
            ));
        }
        if self.nats_url.is_empty() {
            return Err(ConfigError("NATS_URL is required".into()));
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn validate_rejects_zero_port() {
        let config = Config {
            port: 0,
            database_url: "postgres://localhost/catalog".into(),
            auth_service_url: "http://auth".into(),
            service_role_token: "t".into(),
            nats_url: "nats://n".into(),
        };

        assert!(config.validate().is_err());
    }

    #[test]
    fn validate_rejects_empty_database_url() {
        let config = Config {
            port: 8082,
            database_url: String::new(),
            auth_service_url: "http://auth".into(),
            service_role_token: "t".into(),
            nats_url: "nats://n".into(),
        };

        assert!(config.validate().is_err());
    }

    #[test]
    fn validate_accepts_valid_config() {
        let config = Config {
            port: 8082,
            database_url: "postgres://localhost/catalog".into(),
            auth_service_url: "http://auth".into(),
            service_role_token: "t".into(),
            nats_url: "nats://n".into(),
        };

        assert!(config.validate().is_ok());
    }
}
