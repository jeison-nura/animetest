-- Seeded titles carry fixed ids; new ones continue after them.
CREATE SEQUENCE IF NOT EXISTS entries_id_seq OWNED BY entries.id;
SELECT setval('entries_id_seq', COALESCE((SELECT max(id) FROM entries), 0) + 1, false);
ALTER TABLE entries ALTER COLUMN id SET DEFAULT nextval('entries_id_seq');
