-- Pictures are small, so they live in the database and change in the same transaction as the game.
CREATE TABLE pictures (
    sha256  TEXT PRIMARY KEY,
    mime    TEXT NOT NULL CHECK (mime IN ('image/jpeg', 'image/png')),
    content BLOB NOT NULL
) STRICT;

ALTER TABLE games ADD COLUMN picture_sha256 TEXT REFERENCES pictures (sha256);
