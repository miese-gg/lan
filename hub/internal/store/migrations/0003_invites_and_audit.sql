CREATE TABLE invites (
    id         TEXT PRIMARY KEY,
    role       TEXT NOT NULL CHECK (role IN ('member', 'admin')),
    code_hash  TEXT NOT NULL UNIQUE,
    -- Readable only for open member invites, so that the panel can show them.
    code       TEXT,
    -- NULL for an invite created on the hub's command line.
    created_by TEXT REFERENCES users (id),
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    used_at    INTEGER,
    used_by    TEXT REFERENCES users (id),
    revoked_at INTEGER,
    CHECK (code IS NULL OR (role = 'member' AND used_at IS NULL AND revoked_at IS NULL)),
    CHECK (used_at IS NULL OR revoked_at IS NULL)
) STRICT;

CREATE INDEX invites_by_time ON invites (created_at, id);

CREATE TABLE audit_log (
    seq           INTEGER PRIMARY KEY AUTOINCREMENT,
    at            INTEGER NOT NULL,
    action        TEXT NOT NULL,
    actor_type    TEXT NOT NULL CHECK (actor_type IN ('user', 'code', 'host')),
    actor_user_id TEXT REFERENCES users (id),
    via           TEXT CHECK (via IN ('desktop', 'panel')),
    details_json  TEXT NOT NULL,
    CHECK ((actor_type = 'user') = (actor_user_id IS NOT NULL)),
    CHECK ((actor_type = 'user') = (via IS NOT NULL))
) STRICT;

CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN SELECT RAISE(ABORT, 'audit entries cannot be changed'); END;
CREATE TRIGGER audit_log_no_delete BEFORE DELETE ON audit_log
BEGIN SELECT RAISE(ABORT, 'audit entries cannot be deleted'); END;
