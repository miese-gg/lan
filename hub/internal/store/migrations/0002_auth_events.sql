-- IDs of signed requests that were already used. Rows are removed once their time is over.
CREATE TABLE auth_events (
    event_id   TEXT PRIMARY KEY,
    -- Signing time in Unix seconds, as in the signed event.
    created_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE INDEX auth_events_by_time ON auth_events (created_at);
