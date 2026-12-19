BEGIN;

CREATE TABLE routes (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL DEFAULT '',
    format text NOT NULL CHECK (format IN ('WALKING', 'BUS')),
    program text NOT NULL DEFAULT '',
    photos jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(photos) = 'array'),
    cover text CHECK (cover IS NULL OR photos ? cover),
    deleted_at timestamptz
);

-- Ранее таблица связей допускала произвольные route_id. Не удаляем такие записи.
ALTER TABLE route_points ADD CONSTRAINT route_points_route_fk
    FOREIGN KEY (route_id) REFERENCES routes(id) ON DELETE CASCADE NOT VALID;
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM route_points) THEN
        ALTER TABLE route_points VALIDATE CONSTRAINT route_points_route_fk;
    END IF;
END;
$$;

CREATE TABLE route_history (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    route_id uuid NOT NULL REFERENCES routes(id),
    changed_at timestamptz NOT NULL DEFAULT now(),
    operation text NOT NULL CHECK (operation IN ('UPDATE', 'DELETE')),
    previous jsonb NOT NULL
);
CREATE INDEX route_history_route_idx ON route_history(route_id, changed_at);

COMMIT;
