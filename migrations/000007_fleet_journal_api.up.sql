BEGIN;

ALTER TABLE buses ADD COLUMN deleted_at timestamptz;
CREATE TABLE bus_history (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    bus_id uuid NOT NULL REFERENCES buses(id),
    changed_at timestamptz NOT NULL DEFAULT now(),
    previous jsonb NOT NULL
);

-- До появления административного ввода сообщения создавал только назначенный гид.
ALTER TABLE incidents ADD COLUMN reported_by uuid REFERENCES users(id);
UPDATE incidents SET reported_by = guide_id;
ALTER TABLE incidents ALTER COLUMN reported_by SET NOT NULL;
ALTER TABLE incidents ADD COLUMN deleted_at timestamptz;
CREATE INDEX incidents_active_idx ON incidents(occurred_at DESC, id) WHERE deleted_at IS NULL;
CREATE INDEX tours_guide_idx ON tours(guide_id);

COMMIT;
