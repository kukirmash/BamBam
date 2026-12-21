CREATE TABLE staff_passports (
    user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    passport_series bytea NOT NULL,
    passport_number bytea NOT NULL
);
