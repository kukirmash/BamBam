BEGIN;

CREATE TABLE points (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL DEFAULT '',
    latitude double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    photos jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(photos) = 'array'),
    cover text CHECK (cover IS NULL OR photos ? cover)
);

-- Порядок задаётся отдельно для каждого маршрута.
CREATE TABLE route_points (
    route_id uuid NOT NULL,
    position integer NOT NULL CHECK (position > 0),
    point_id uuid NOT NULL REFERENCES points(id) ON DELETE RESTRICT,
    PRIMARY KEY (route_id, position)
);
CREATE INDEX route_points_point_idx ON route_points(point_id);

-- Снимок сохраняется в той же транзакции и остаётся доступным после удаления.
CREATE TABLE point_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    point_id uuid NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now(),
    operation text NOT NULL,
    previous jsonb NOT NULL
);

CREATE FUNCTION archive_point() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO point_history (point_id, operation, previous)
    VALUES (OLD.id, TG_OP, to_jsonb(OLD));
    RETURN NULL;
END;
$$;

CREATE TRIGGER point_changes AFTER UPDATE OR DELETE ON points
FOR EACH ROW EXECUTE FUNCTION archive_point();

COMMIT;
