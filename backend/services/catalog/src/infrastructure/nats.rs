use std::{sync::Arc, time::Duration};

use async_nats::jetstream::{self, consumer::pull, AckKind};
use futures_util::StreamExt;

use crate::app::{AvailabilityStore, SourceChange};

/// Content creates this stream.
const STREAM: &str = "MNGLIB";
const RETRY: Duration = Duration::from_secs(5);

#[derive(serde::Deserialize)]
#[serde(rename_all = "camelCase")]
struct Payload {
    source_id: i64,
    entry_id: i64,
    kind: String,
    number: f64,
    version: i64,
}

fn parse(subject: &str, payload: &[u8]) -> Option<SourceChange> {
    let available = match subject {
        "source.approved" => true,
        "source.taken_down" => false,
        _ => return None,
    };
    let body: Payload = serde_json::from_slice(payload).ok()?;
    Some(SourceChange {
        source_id: body.source_id,
        entry_id: body.entry_id,
        kind: body.kind,
        number: body.number,
        available,
        version: body.version,
    })
}

/// Keeps availability up to date for as long as the process runs.
pub async fn consume(url: String, store: Arc<dyn AvailabilityStore>) {
    loop {
        if let Err(error) = run(&url, store.as_ref()).await {
            tracing::warn!("event consumer stopped, retrying: {error}");
        }
        tokio::time::sleep(RETRY).await;
    }
}

// The client ignores credentials written in the URL, so they are passed as options.
// shortcut: no percent-decoding; a password with @ : / # needs the url crate.
async fn connect(url: &str) -> Result<async_nats::Client, async_nats::Error> {
    let address: async_nats::ServerAddr = url.parse()?;
    let options = match (address.username(), address.password()) {
        (Some(user), Some(password)) => {
            async_nats::ConnectOptions::with_user_and_password(user.into(), password.into())
        }
        _ => async_nats::ConnectOptions::new(),
    };
    Ok(options.connect(address).await?)
}

async fn run(url: &str, store: &dyn AvailabilityStore) -> Result<(), async_nats::Error> {
    let jetstream = jetstream::new(connect(url).await?);
    let consumer = jetstream
        .get_stream(STREAM)
        .await?
        .create_consumer(pull::Config {
            durable_name: Some("catalog-availability".into()),
            filter_subjects: vec!["source.approved".into(), "source.taken_down".into()],
            ..Default::default()
        })
        .await?;

    let mut messages = consumer.messages().await?;
    while let Some(message) = messages.next().await {
        let message = message?;
        let answer = match parse(&message.subject, &message.payload) {
            Some(change) => match store.apply(change).await {
                Ok(()) => AckKind::Ack,
                Err(error) => {
                    tracing::error!("availability not stored: {error:?}");
                    AckKind::Nak(Some(RETRY))
                }
            },
            // Redelivering a message nobody can read would never end.
            None => {
                tracing::error!("unreadable event on {}", message.subject);
                AckKind::Term
            }
        };
        message.ack_with(answer).await?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use std::{sync::Arc, time::Duration};

    use sea_orm::SqlxPostgresConnector;

    use super::*;
    use crate::app::AvailabilityStore;
    use crate::infrastructure::postgres::PostgresCatalogRepo;

    #[test]
    fn reads_only_well_formed_visibility_events() {
        let body = br#"{"sourceId":4,"entryId":1,"kind":"episode","number":2,"version":10}"#;
        let change = parse("source.approved", body).unwrap();
        assert!(change.available);
        assert_eq!(
            (change.source_id, change.entry_id, change.version),
            (4, 1, 10)
        );
        assert!(!parse("source.taken_down", body).unwrap().available);
        assert!(parse("source.ready", body).is_none());
        assert!(parse("source.approved", br#"{"sourceId":4}"#).is_none());
    }

    // Needs both: CATALOG_TEST_DATABASE_URL and CATALOG_TEST_NATS_URL (JetStream).
    #[tokio::test]
    async fn repeated_and_late_events_leave_the_right_count() {
        let (Ok(database), Ok(nats)) = (
            std::env::var("CATALOG_TEST_DATABASE_URL"),
            std::env::var("CATALOG_TEST_NATS_URL"),
        ) else {
            return;
        };
        if database.is_empty() || nats.is_empty() {
            return;
        }
        let pool = sqlx::postgres::PgPool::connect(&database).await.unwrap();
        sqlx::migrate!("./migrations").run(&pool).await.unwrap();
        let repo = Arc::new(PostgresCatalogRepo::new(
            SqlxPostgresConnector::from_sqlx_postgres_pool(pool),
        ));

        let jetstream = async_nats::jetstream::new(connect(&nats).await.unwrap());
        jetstream
            .get_or_create_stream(async_nats::jetstream::stream::Config {
                name: STREAM.into(),
                subjects: vec!["source.>".into()],
                ..Default::default()
            })
            .await
            .unwrap();

        // Entry 1 is a seeded anime. Fresh ids so earlier runs do not interfere.
        let base = std::time::UNIX_EPOCH.elapsed().unwrap().as_micros() as i64;
        let number = 9000 + (base % 500);
        let publish =
            |subject: &'static str, source: i64, kind: &str, episode: i64, version: i64| {
                let body = serde_json::json!({
                    "sourceId": source, "entryId": 1, "kind": kind,
                    "number": episode, "version": version,
                })
                .to_string();
                let jetstream = jetstream.clone();
                async move {
                    jetstream
                        .publish(subject, body.into())
                        .await
                        .unwrap()
                        .await
                        .unwrap();
                }
            };

        let consumer = tokio::spawn(consume(nats.clone(), repo.clone()));
        // Two providers of one episode count once; repeats change nothing.
        for _ in 0..3 {
            publish("source.approved", base, "episode", number, 1).await;
            publish("source.approved", base + 1, "episode", number, 1).await;
        }
        publish("source.approved", base + 2, "episode", number + 1, 1).await;
        publish("source.taken_down", base + 2, "episode", number + 1, 5).await;
        publish("source.approved", base + 2, "episode", number + 1, 1).await; // late copy
        publish("source.approved", base + 3, "chapter", number + 2, 1).await; // not an anime episode
        publish("source.approved", base + 4, "episode", number + 3, 1).await; // last: all done

        let mine = || async {
            let mut found = repo.numbers(1).await.unwrap();
            found.retain(|n| (number as f64..=(number + 3) as f64).contains(n));
            found
        };
        for _ in 0..100 {
            if mine().await.contains(&((number + 3) as f64)) {
                break;
            }
            tokio::time::sleep(Duration::from_millis(100)).await;
        }
        assert_eq!(mine().await, vec![number as f64, (number + 3) as f64]);
        consumer.abort();
    }
}
