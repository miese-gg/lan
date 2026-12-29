package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Actor says who caused a change, for the audit log.
type Actor struct {
	kind   string
	userID string
	via    string
}

var (
	// Host is the hub itself, or someone using its command line.
	Host = Actor{kind: "host"}
	// codeHolder is someone redeeming a one-time code.
	codeHolder = Actor{kind: "code"}
)

// Desktop is a user signed in with their key.
func Desktop(userID string) Actor { return Actor{"user", userID, "desktop"} }

// details holds exactly the fields that auth/audit-log.md lists for an action.
type details map[string]any

// audit writes an entry as part of the change it describes.
func audit(ctx context.Context, tx *sql.Tx, now time.Time, actor Actor, action string, fields details) error {
	text, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		"INSERT INTO audit_log (at, action, actor_type, actor_user_id, via, details_json) VALUES (?, ?, ?, ?, ?, ?)",
		now.UnixMilli(), action, actor.kind, nullable(actor.userID), nullable(actor.via), string(text))
	return err
}

func nullable(text string) any {
	if text == "" {
		return nil
	}
	return text
}
