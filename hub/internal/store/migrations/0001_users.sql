-- Times are Unix milliseconds in UTC.

CREATE TABLE users (
    id           TEXT PRIMARY KEY,
    nickname     TEXT NOT NULL,
    -- NFC and case-folded form, so that "Flo" and "flo" cannot both exist.
    nickname_key TEXT NOT NULL UNIQUE,
    role         TEXT NOT NULL CHECK (role IN ('member', 'admin')),
    ncryptsec    TEXT NOT NULL,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER
) STRICT;

-- All keys a user ever had. A key can never be used by two accounts or a second time.
CREATE TABLE user_keys (
    pubkey       TEXT PRIMARY KEY CHECK (length(pubkey) = 64),
    user_id      TEXT NOT NULL REFERENCES users (id),
    activated_at INTEGER NOT NULL,
    revoked_at   INTEGER,
    origin       TEXT NOT NULL CHECK (origin IN ('registration', 'rotation', 'recovery')),
    old_key_sig  TEXT,
    new_key_sig  TEXT,
    CHECK ((origin = 'rotation') = (old_key_sig IS NOT NULL)),
    CHECK ((origin = 'rotation') = (new_key_sig IS NOT NULL))
) STRICT;

CREATE UNIQUE INDEX one_active_key_per_user ON user_keys (user_id) WHERE revoked_at IS NULL;
CREATE INDEX user_keys_by_user ON user_keys (user_id, activated_at);
