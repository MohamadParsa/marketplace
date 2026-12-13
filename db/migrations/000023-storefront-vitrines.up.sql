CREATE TABLE storefront_vitrines (
    id text PRIMARY KEY,
    version integer NOT NULL CHECK (version > 0),
    published boolean NOT NULL DEFAULT false,
    payload jsonb NOT NULL
);

CREATE TABLE storefront_vitrine_domains (
    host text PRIMARY KEY,
    vitrine_id text NOT NULL REFERENCES storefront_vitrines(id) ON DELETE CASCADE,
    verified boolean NOT NULL DEFAULT false
);

CREATE INDEX storefront_vitrine_domains_vitrine ON storefront_vitrine_domains(vitrine_id);
