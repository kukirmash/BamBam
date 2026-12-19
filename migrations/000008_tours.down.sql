BEGIN;
DROP INDEX tours_active_guide_idx, tours_active_driver_idx, tours_schedule_idx;
ALTER TABLE tours
    DROP CONSTRAINT tour_status_valid,
    DROP CONSTRAINT tour_price_positive,
    DROP CONSTRAINT tour_pickup_pair,
    DROP COLUMN pickup_place,
    DROP COLUMN pickup_at,
    DROP COLUMN registration_closed_at,
    DROP COLUMN actual_start,
    DROP COLUMN actual_end,
    DROP COLUMN reason,
    DROP COLUMN deviations,
    DROP COLUMN deleted_at;
COMMIT;
