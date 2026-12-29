CREATE TABLE storefront_sms_campaign_visits (
    session_id uuid NOT NULL,
    campaign text NOT NULL CHECK (campaign ~ '^[a-z][a-z0-9-]{0,62}$' AND campaign !~ '[0-9]{5}'),
    content text NOT NULL CHECK (content IN ('handsfree', 'powerbank')),
    visited_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, campaign, content)
);

CREATE INDEX storefront_sms_campaign_visits_visited_at_idx ON storefront_sms_campaign_visits (visited_at);
