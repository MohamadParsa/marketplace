CREATE TABLE IF NOT EXISTS finance_payout_receipts (
    payment_id TEXT PRIMARY KEY,
    data BYTEA NOT NULL
);
