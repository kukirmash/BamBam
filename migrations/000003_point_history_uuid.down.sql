BEGIN;

ALTER TABLE point_history
    DROP COLUMN id,
    DROP CONSTRAINT point_history_revision_key,
    ADD PRIMARY KEY (revision);
ALTER TABLE point_history RENAME COLUMN revision TO id;

COMMIT;
