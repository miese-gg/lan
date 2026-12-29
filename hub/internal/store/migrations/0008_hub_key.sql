-- The hub signs the client that it contains with this key.
CREATE TABLE hub_key (
    id     INTEGER PRIMARY KEY CHECK (id = 1),
    secret BLOB NOT NULL CHECK (length(secret) = 32)
) STRICT;

-- The client is the only game without an owner.
ALTER TABLE games ALTER COLUMN owner_user_id DROP NOT NULL;
UPDATE games SET owner_user_id = NULL WHERE id = '@miese-client';
INSERT INTO games (id, title, description_md, tags_json, created_at)
VALUES ('@miese-client', 'miese.gg LAN client', '', '[]', unixepoch() * 1000) ON CONFLICT DO NOTHING;
