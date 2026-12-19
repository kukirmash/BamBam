BEGIN;

DROP INDEX tours_guide_idx;
DROP INDEX incidents_active_idx;
ALTER TABLE incidents DROP COLUMN deleted_at, DROP COLUMN reported_by;
DROP TABLE bus_history;
ALTER TABLE buses DROP COLUMN deleted_at;

COMMIT;
