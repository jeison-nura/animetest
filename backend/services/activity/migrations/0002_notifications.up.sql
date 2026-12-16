-- One notice per user and episode or chapter, however many sources or events announce it.
CREATE TABLE IF NOT EXISTS notifications (
    id         bigserial PRIMARY KEY,
    user_id    text NOT NULL,
    catalog_id bigint NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('episode', 'chapter')),
    number     double precision NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, catalog_id, kind, number)
);

CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications(user_id, id DESC);
