-- Existing sources start unreviewed, so nothing becomes visible by migrating.
ALTER TABLE sources
    ADD COLUMN IF NOT EXISTS review_status text NOT NULL DEFAULT 'pending_review'
        CHECK (review_status IN ('pending_review', 'approved', 'rejected', 'taken_down')),
    ADD COLUMN IF NOT EXISTS reviewed_by text,
    ADD COLUMN IF NOT EXISTS reviewed_at timestamptz,
    ADD COLUMN IF NOT EXISTS review_reason text;

-- Audit trail: one row per decision, never updated.
CREATE TABLE IF NOT EXISTS source_reviews (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id   bigint NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    decision    text NOT NULL,
    admin_id    text NOT NULL,
    reason      text,
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_sources_review ON sources(review_status, id);
