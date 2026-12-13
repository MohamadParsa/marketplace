CREATE TABLE storefront_vitrine_media (
    vitrine_id text NOT NULL REFERENCES storefront_vitrines(id) ON DELETE CASCADE,
    id text NOT NULL,
    width integer NOT NULL CHECK (width > 0),
    height integer NOT NULL CHECK (height > 0),
    media bytea NOT NULL,
    PRIMARY KEY (vitrine_id, id)
);
