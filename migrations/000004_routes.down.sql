BEGIN;
DROP TABLE route_history;
-- Каскад удаляет только связи маршрутов, созданных после миграции.
DELETE FROM routes;
ALTER TABLE route_points DROP CONSTRAINT route_points_route_fk;
DROP TABLE routes;
COMMIT;
