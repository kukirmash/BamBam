BEGIN;
CREATE TABLE users (
    id uuid PRIMARY KEY,
    role text NOT NULL CHECK (role IN ('CLIENT','GUIDE','DRIVER','ADMIN')),
    last_name text NOT NULL,
    first_name text NOT NULL,
    middle_name text,
    birth_date date NOT NULL,
    phone text NOT NULL UNIQUE,
    email text,
    password_hash text NOT NULL
);
CREATE TABLE clients (
    user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    passport_series bytea NOT NULL,
    passport_number bytea NOT NULL
);
CREATE TABLE admins (user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE);
CREATE TABLE guides (
    user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    available boolean NOT NULL,
    hourly_rate numeric(12,2) NOT NULL CHECK (hourly_rate >= 0)
);
CREATE TABLE drivers (
    user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    available boolean NOT NULL,
    hourly_rate numeric(12,2) NOT NULL CHECK (hourly_rate >= 0)
);
CREATE TABLE sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    refresh_id uuid NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);
COMMIT;
