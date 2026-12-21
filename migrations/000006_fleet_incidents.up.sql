BEGIN;

CREATE TABLE buses (
    id uuid PRIMARY KEY,
    plate text NOT NULL UNIQUE CHECK (btrim(plate) <> ''),
    capacity integer NOT NULL CHECK (capacity > 0),
    available boolean NOT NULL
);

-- Экскурсия связывает маршрут и его ресурсы. Происшествие без экскурсии невозможно.
CREATE TABLE tours (
    id uuid PRIMARY KEY,
    route_id uuid NOT NULL REFERENCES routes(id),
    meeting_point_id uuid NOT NULL REFERENCES points(id),
    guide_id uuid NOT NULL REFERENCES guides(user_id),
    driver_id uuid REFERENCES drivers(user_id),
    bus_id uuid REFERENCES buses(id),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
    price numeric(12,2) NOT NULL CHECK (price >= 0),
    seat_limit integer NOT NULL CHECK (seat_limit > 0),
    status text NOT NULL CHECK (btrim(status) <> ''),
    CHECK ((bus_id IS NULL) = (driver_id IS NULL))
);
CREATE INDEX tours_meeting_point_idx ON tours(meeting_point_id);
CREATE INDEX tours_bus_idx ON tours(bus_id);

CREATE TABLE incidents (
    id uuid PRIMARY KEY,
    tour_id uuid NOT NULL REFERENCES tours(id),
    guide_id uuid NOT NULL REFERENCES guides(user_id),
    occurred_at timestamptz NOT NULL,
    description text NOT NULL CHECK (btrim(description) <> ''),
    photos jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(photos) = 'array'),
    admin_id uuid REFERENCES admins(user_id),
    decision text CHECK (decision IN ('Продолжить', 'Прекратить')),
    CHECK ((admin_id IS NULL) = (decision IS NULL))
);
CREATE INDEX incidents_tour_idx ON incidents(tour_id, occurred_at);

COMMIT;
