CREATE TABLE catalog_alert_contacts (
    user_id text PRIMARY KEY REFERENCES review_users(id) ON DELETE CASCADE,
    email text NOT NULL,
    verified boolean NOT NULL DEFAULT false,
    challenge text NOT NULL DEFAULT '',
    expires_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX catalog_alert_contacts_challenge ON catalog_alert_contacts(challenge) WHERE challenge <> '';

CREATE TABLE catalog_product_alerts (
    id text PRIMARY KEY,
    user_id text NOT NULL REFERENCES review_users(id) ON DELETE CASCADE,
    product_id text NOT NULL,
    variant_id text NOT NULL DEFAULT '',
    email text NOT NULL,
    consent text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    stock boolean NOT NULL,
    discount boolean NOT NULL,
    cheaper boolean NOT NULL,
    baseline_price bigint NOT NULL,
    observed_discount bigint NOT NULL,
    next_check timestamptz NOT NULL
);
CREATE INDEX catalog_product_alerts_due ON catalog_product_alerts(next_check, id) WHERE stock OR discount OR cheaper;
CREATE INDEX catalog_product_alerts_user ON catalog_product_alerts(user_id) WHERE stock OR discount OR cheaper;

CREATE TABLE catalog_alert_emails (
    id text PRIMARY KEY,
    user_id text NOT NULL REFERENCES review_users(id) ON DELETE CASCADE,
    email text NOT NULL,
    alert_id text NOT NULL DEFAULT '',
    consent text NOT NULL DEFAULT '',
    challenge text NOT NULL DEFAULT '',
    subject text NOT NULL,
    body text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','sending','accepted','failed','unknown','cancelled')),
    attempts integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL,
    due_at timestamptz NOT NULL,
    lease_until timestamptz,
    history jsonb NOT NULL DEFAULT '[]'::jsonb
);
CREATE INDEX catalog_alert_emails_due ON catalog_alert_emails(due_at, id) WHERE status = 'pending';
CREATE INDEX catalog_alert_emails_leased ON catalog_alert_emails(lease_until) WHERE status = 'sending';
CREATE INDEX catalog_alert_emails_contact ON catalog_alert_emails(user_id, created_at) WHERE challenge <> '';
