CREATE TABLE review_panel_overview (
    singleton boolean PRIMARY KEY CHECK (singleton),
    payload jsonb NOT NULL
);
