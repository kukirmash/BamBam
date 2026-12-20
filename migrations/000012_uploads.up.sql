CREATE TABLE uploads (
    id uuid PRIMARY KEY,
    owner_id uuid NOT NULL REFERENCES users(id),
    purpose text NOT NULL CHECK (purpose IN ('catalog','incident')),
    mime text NOT NULL CHECK (mime IN ('image/jpeg','image/png','image/webp')),
    data bytea NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 12582912),
    created_at timestamptz NOT NULL DEFAULT now()
);
