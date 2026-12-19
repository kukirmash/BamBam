BEGIN;

-- Отметки поступают из регистрации участников, независимо от публикации отзыва.
CREATE TABLE attendance (
    tour_id uuid NOT NULL REFERENCES tours(id),
    client_id uuid NOT NULL REFERENCES clients(user_id),
    guide_id uuid NOT NULL REFERENCES guides(user_id),
    marked_at timestamptz NOT NULL DEFAULT now(),
    result text NOT NULL CHECK (result IN ('Присутствовал', 'Не явился')),
    PRIMARY KEY (tour_id, client_id)
);
CREATE INDEX attendance_client_idx ON attendance(client_id, tour_id) WHERE result = 'Присутствовал';

CREATE TABLE reviews (
    id uuid PRIMARY KEY,
    tour_id uuid NOT NULL,
    client_id uuid NOT NULL,
    rating integer NOT NULL CHECK (rating BETWEEN 1 AND 5),
    text text NOT NULL DEFAULT '',
    photo bytea,
    photo_type text NOT NULL DEFAULT '',
    published_at timestamptz NOT NULL,
    FOREIGN KEY (tour_id, client_id) REFERENCES attendance(tour_id, client_id),
    UNIQUE (tour_id, client_id),
    CHECK ((photo IS NULL AND photo_type = '') OR
           (photo IS NOT NULL AND octet_length(photo) BETWEEN 1 AND 12582912
            AND photo_type IN ('image/jpeg','image/png','image/webp')))
);
CREATE INDEX reviews_client_idx ON reviews(client_id, published_at DESC, id);
CREATE INDEX reviews_published_idx ON reviews(published_at DESC, id);
COMMIT;
