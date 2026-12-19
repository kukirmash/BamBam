BEGIN;
DROP TABLE notifications, tour_reports;
ALTER TABLE attendance DROP COLUMN contract_number;
DROP TABLE bank_requests;
DROP VIEW occupied_seats;
DROP TABLE contracts;
COMMIT;
