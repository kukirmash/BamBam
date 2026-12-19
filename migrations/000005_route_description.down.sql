-- Объединённый текст остаётся в описании.
ALTER TABLE routes ADD COLUMN program text NOT NULL DEFAULT '';
