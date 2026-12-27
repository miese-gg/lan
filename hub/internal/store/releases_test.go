package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestSharedControlVectors(t *testing.T) {
	type view struct {
		YankReason *string `json:"yank_reason"`
		Rule       string  `json:"version_rule"`
		Latest     *int64  `json:"latest_seq"`
		Selected   *int64  `json:"selected_seq"`
		Yanked     []int64 `json:"yanked_seqs"`
	}
	var file struct {
		Fixtures struct {
			Roles map[string]string
			Games map[string]struct {
				Owner    string
				Releases map[string]struct {
					Seq int `json:"version_seq"`
				}
			}
		}
		Cases []struct {
			Name       string
			Operations []struct {
				Action, Client, Reason string
				UserID                 string  `json:"user_id"`
				CommitOK               bool    `json:"commit_ok"`
				GameID                 string  `json:"game_id"`
				ReleaseID              *string `json:"release_id"`
				Required               bool
			}
			Expected []struct {
				Status int
				Error  string
				Game   *view
			}
			Audit []struct {
				Action, Actor string
				GameID        string `json:"game_id"`
				ReleaseID     any    `json:"release_id"`
				Detail        any
			}
		}
	}
	readVectors(t, "release-control-v1.json", &file)
	reasons := map[error]string{
		ErrNotOwner: "release_ownership_rejected", ErrAdminRequired: "admin_required", ErrReleaseNotFound: "release_not_found",
		ErrGameNotFound: "game_not_found", ErrGameMismatch: "release_game_mismatch", ErrWithdrawn: "release_state_rejected",
	}
	tested := 0
cases:
	for _, test := range file.Cases {
		for _, o := range test.Operations {
			// The panel does not exist yet; database failures have their own test.
			if o.Client != "desktop" || !o.CommitOK {
				continue cases
			}
		}
		tested++
		t.Run(test.Name, func(t *testing.T) {
			ctx, store := context.Background(), mustOpen(t, t.TempDir())
			for id, role := range file.Fixtures.Roles {
				store.mustExec(t, "INSERT INTO users VALUES (?, ?, ?, ?, 'x', 1, NULL)", id, id, id, role)
			}
			for id, g := range file.Fixtures.Games {
				store.mustExec(t, "INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES (?, 'Game', '', '[]', ?, 1)", id, g.Owner)
				for release, r := range g.Releases {
					store.addRelease(t, id, release, r.Seq, false)
				}
			}
			for index, o := range test.Operations {
				user, release := User{ID: o.UserID, Role: file.Fixtures.Roles[o.UserID]}, ""
				if o.ReleaseID != nil {
					release = *o.ReleaseID
				}
				var game Game
				var err error
				switch o.Action {
				case "yank_release":
					game, err = store.YankRelease(ctx, user, release, o.Reason, start)
				case "undo_release":
					game, err = store.UnyankRelease(ctx, user, release, start)
				case "yank_game":
					game, err = store.YankGame(ctx, user, o.GameID, o.Reason, start)
				case "undo_game":
					game, err = store.UnyankGame(ctx, user, o.GameID, start)
				case "choose":
					game, err = store.ChooseVersion(ctx, user, o.GameID, release, o.Required, start)
				default:
					t.Fatalf("unknown action %s", o.Action)
				}
				want := test.Expected[index]
				if err != nil {
					label := err.Error()
					for known, text := range reasons {
						if errors.Is(err, known) {
							label = text
						}
					}
					if label != want.Error {
						t.Errorf("operation %d: got %s, want %q", index+1, label, want.Error)
					}
					continue
				}
				if want.Game == nil {
					t.Errorf("operation %d was accepted, want %s", index+1, want.Error)
					continue
				}
				got := view{Rule: "newest", Yanked: []int64{}}
				if game.YankedAt != nil {
					got.YankReason = &game.YankReason
				}
				for _, r := range game.Releases {
					if r.YankedAt != nil {
						got.Yanked = append(got.Yanked, r.Seq)
						continue
					}
					got.Latest = &r.Seq
					if r.ID == game.SelectedID {
						got.Selected, got.Rule = &r.Seq, "recommended"
						if game.Required {
							got.Rule = "required"
						}
					}
				}
				if !reflect.DeepEqual(got, *want.Game) {
					t.Errorf("operation %d: got %+v, want %+v", index+1, got, *want.Game)
				}
			}
			rows := auditRows(t, store)
			if len(rows) != len(test.Audit) {
				t.Fatalf("audit %+v, want %+v", rows, test.Audit)
			}
			for index, want := range test.Audit {
				row := rows[index]
				detail := row.Details["reason"]
				if row.Action == "version_choose" {
					detail = row.Details["version_rule"]
				}
				if row.Action != want.Action || row.ActorUserID != want.Actor || row.Details["game_id"] != want.GameID ||
					row.Details["release_id"] != want.ReleaseID || detail != want.Detail {
					t.Errorf("audit entry %+v, want %+v", row, want)
				}
			}
		})
	}
	if tested < 18 {
		t.Errorf("only %d cases were tested", tested)
	}
}

func TestFailedChoiceChangesNothing(t *testing.T) {
	ctx, store := context.Background(), withUploader(t)
	admin := User{ID: other, Role: "admin"}
	store.mustExec(t, "INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES ('game', 'Game', '', '[]', ?, 1)", uploader)
	store.addRelease(t, "game", "r1", 1, false)
	if _, err := store.ChooseVersion(ctx, admin, "game", "r1", true, start); err != nil {
		t.Fatal(err)
	}
	store.mustExec(t, "CREATE TRIGGER broken BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'broken'); END")
	if _, err := store.YankRelease(ctx, admin, "r1", "broken", start); err == nil {
		t.Error("withdrawn without audit entry")
	}
	if game, err := store.Game(ctx, "game"); err != nil || game.SelectedID != "r1" || !game.Required || game.Releases[0].YankedAt != nil {
		t.Errorf("game %+v, %v", game, err)
	}
}
