-- Screenshots are pictures, too. A higher number was added later.
CREATE TABLE screenshots (
    number  INTEGER PRIMARY KEY,
    game_id TEXT NOT NULL REFERENCES games (id),
    sha256  TEXT NOT NULL REFERENCES pictures (sha256),
    UNIQUE (game_id, sha256)
) STRICT;

CREATE INDEX screenshots_sha256 ON screenshots (sha256);
