BEGIN;

UPDATE routes
SET description = concat_ws(E'\n\n', NULLIF(description, ''), program)
WHERE btrim(program) <> '' AND program <> description;

ALTER TABLE routes DROP COLUMN program;

COMMIT;
