-- The hash of the secret in the link to the kiosk screen. There is at most one such link.
CREATE TABLE kiosk (
    id       INTEGER PRIMARY KEY CHECK (id = 1),
    key_hash TEXT NOT NULL
) STRICT;
