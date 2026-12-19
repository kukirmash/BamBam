BEGIN;

-- Документы и операции сохраняются вместе с породившей их версией договора.
CREATE TABLE contracts (
    number bigserial PRIMARY KEY,
    tour_id uuid NOT NULL REFERENCES tours(id),
    client_id uuid NOT NULL REFERENCES clients(user_id),
    expires_at timestamptz NOT NULL,
    passport_series bytea NOT NULL,
    passport_number bytea NOT NULL,
    document jsonb NOT NULL,
    CHECK ((document->>'number')::bigint = number AND
           (document->>'tourId')::uuid = tour_id AND
           (document->>'clientId')::uuid = client_id)
);
CREATE INDEX contracts_client_idx ON contracts(client_id, number DESC);
CREATE INDEX contracts_tour_idx ON contracts(tour_id,client_id);
CREATE UNIQUE INDEX ticket_qr_idx ON contracts ((document#>>'{ticket,qrCode}'))
    WHERE document ? 'ticket';

-- Истечение резерва учитывается при чтении даже без фонового процесса.
CREATE VIEW occupied_seats AS
 SELECT number, tour_id, client_id FROM contracts
 WHERE document->>'status' = 'Оплачен' OR
       (document->>'status' IN ('Зарезервирован','Ожидает оплаты') AND
       (expires_at > statement_timestamp() OR
        document#>>'{payments,-1,status}' IN ('Ожидает подтверждения','На сверке')));

CREATE TABLE bank_requests (
    request_id uuid PRIMARY KEY,
    contract_number bigint NOT NULL REFERENCES contracts(number),
    kind text NOT NULL CHECK (kind IN ('payment','refund')),
    original_code text NOT NULL,
    amount numeric(12,2) NOT NULL CHECK(amount > 0),
    requested_at timestamptz NOT NULL,
    status text NOT NULL,
    bank_code text,
    confirmed_at timestamptz,
    discrepancy text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX bank_code_idx ON bank_requests(bank_code) WHERE bank_code IS NOT NULL;
CREATE INDEX bank_queue_idx ON bank_requests(status,requested_at);
ALTER TABLE attendance ADD COLUMN contract_number bigint UNIQUE REFERENCES contracts(number);
CREATE TABLE tour_reports (
    tour_id uuid PRIMARY KEY REFERENCES tours(id),
    report jsonb NOT NULL
);
CREATE TABLE notifications (
    event_key text PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id),
    tour_id uuid NOT NULL REFERENCES tours(id),
    message text NOT NULL,
    available_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_inbox_idx ON notifications(user_id,available_at DESC);
COMMIT;
