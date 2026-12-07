-- A claim survives disconnects and process restarts. Expired payloads leave a
-- small key tombstone so a delayed retry cannot create another entry.
CREATE TABLE request_receipts (
 request_key text PRIMARY KEY,
 fingerprint bytea NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 status integer,
 response bytea
);
CREATE INDEX request_receipts_payload_age ON request_receipts(created_at) WHERE response IS NOT NULL;
