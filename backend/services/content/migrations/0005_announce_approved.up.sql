-- Sources approved before source.approved existed, so Catalog learns about them.
INSERT INTO outbox (subject, payload)
SELECT 'source.approved', jsonb_build_object('sourceId', id, 'entryId', entry_id, 'kind', kind, 'number', number,
    'version', (extract(epoch FROM clock_timestamp()) * 1000000)::bigint)
FROM sources WHERE review_status = 'approved' ORDER BY id;
