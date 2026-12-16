DROP INDEX IF EXISTS idx_sources_review;
DROP TABLE IF EXISTS source_reviews;
ALTER TABLE sources
    DROP COLUMN IF EXISTS review_status,
    DROP COLUMN IF EXISTS reviewed_by,
    DROP COLUMN IF EXISTS reviewed_at,
    DROP COLUMN IF EXISTS review_reason;
