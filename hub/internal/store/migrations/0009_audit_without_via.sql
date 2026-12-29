-- Everyone signs in with the client, so the audit log no longer notes how.
CREATE TABLE audit_log_new (
    seq           INTEGER PRIMARY KEY AUTOINCREMENT,
    at            INTEGER NOT NULL,
    action        TEXT NOT NULL,
    actor_type    TEXT NOT NULL CHECK (actor_type IN ('user', 'code', 'host')),
    actor_user_id TEXT REFERENCES users (id),
    details_json  TEXT NOT NULL,
    CHECK ((actor_type = 'user') = (actor_user_id IS NOT NULL))
) STRICT;
INSERT INTO audit_log_new (seq, at, action, actor_type, actor_user_id, details_json)
SELECT seq, at, action, actor_type, actor_user_id, details_json FROM audit_log;
DROP TABLE audit_log;
ALTER TABLE audit_log_new RENAME TO audit_log;

CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN SELECT RAISE(ABORT, 'audit entries cannot be changed'); END;
CREATE TRIGGER audit_log_no_delete BEFORE DELETE ON audit_log
BEGIN SELECT RAISE(ABORT, 'audit entries cannot be deleted'); END;
