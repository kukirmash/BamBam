BEGIN;

ALTER TABLE tours
    ADD COLUMN pickup_place text,
    ADD COLUMN pickup_at timestamptz,
    ADD COLUMN registration_closed_at timestamptz,
    ADD COLUMN actual_start timestamptz,
    ADD COLUMN actual_end timestamptz,
    ADD COLUMN reason text,
    ADD COLUMN deviations text,
    ADD COLUMN deleted_at timestamptz,
    ADD CONSTRAINT tour_pickup_pair CHECK ((pickup_place IS NULL) = (pickup_at IS NULL)),
    ADD CONSTRAINT tour_price_positive CHECK (price > 0) NOT VALID,
    ADD CONSTRAINT tour_status_valid CHECK (status IN ('Запланирована','Проводится','Проведена','Прервана','Отменена')) NOT VALID;

CREATE INDEX tours_active_guide_idx ON tours(guide_id, starts_at, ends_at)
    WHERE deleted_at IS NULL AND status IN ('Запланирована','Проводится');
CREATE INDEX tours_active_driver_idx ON tours(driver_id, starts_at, ends_at)
    WHERE deleted_at IS NULL AND status IN ('Запланирована','Проводится');
CREATE INDEX tours_schedule_idx ON tours(starts_at, id) WHERE deleted_at IS NULL;

COMMIT;
