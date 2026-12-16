-- What Content has made visible, one row per source, filled from its events.
CREATE TABLE IF NOT EXISTS source_availability (
    source_id bigint PRIMARY KEY,
    entry_id  bigint NOT NULL,
    kind      text NOT NULL,
    number    double precision NOT NULL,
    available boolean NOT NULL,
    version   bigint NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_availability_entry ON source_availability(entry_id);
