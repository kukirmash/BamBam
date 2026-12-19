BEGIN;

-- Сохраняем исходную последовательность для упорядочивания снимков.
ALTER TABLE point_history RENAME COLUMN id TO revision;
ALTER TABLE point_history
    DROP CONSTRAINT point_history_pkey,
    ADD COLUMN id uuid NOT NULL DEFAULT gen_random_uuid(),
    ADD PRIMARY KEY (id),
    ADD UNIQUE (revision);

COMMIT;
