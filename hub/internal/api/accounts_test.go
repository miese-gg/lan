package api

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/nickname"
	"github.com/miese-gg/lan/hub/internal/nip49"
	"github.com/miese-gg/lan/hub/internal/store"
)

const (
	testBackup = "ncryptsec1qgg9947rlpvqu76pj5ecreduf9jxhselq2nae2kghhvd5g7dgjtcxfqtd67p9m0w57lspw8gsq6yphnm8623nsl8xn9j4jdzz84zm3frztj3z7s35vpzmqf6ksu8r89qk5z2zxfmu5gv8th8wclt0h4p"
	testSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

func readVectors(t *testing.T, name string, target any) {
	t.Helper()
	data, err := os.ReadFile("../../../spec/protocol/test-vectors/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func TestSharedRequestVectors(t *testing.T) {
	var registration, admin struct {
		Cases []struct {
			Name        string
			RequestType string `json:"request_type"`
			Valid       bool
			Request     json.RawMessage
		}
	}
	var rules struct {
		Nicknames []struct {
			Name, Nickname string
			Valid          bool
		}
		Backups []struct {
			Name, Ncryptsec string
			Valid           bool
		}
	}
	readVectors(t, "registration-v1.json", &rules)
	for _, test := range rules.Nicknames {
		if nickname.Valid(test.Nickname) != test.Valid {
			t.Errorf("nickname %s: want %t", test.Name, test.Valid)
		}
	}
	for _, test := range rules.Backups {
		if nip49.Valid(test.Ncryptsec) != test.Valid {
			t.Errorf("backup %s: want %t", test.Name, test.Valid)
		}
	}
	if len(rules.Nicknames) == 0 || len(rules.Backups) == 0 {
		t.Error("no rules")
	}
	readVectors(t, "registration-v1.json", &registration)
	readVectors(t, "admin-codes-v1.json", &admin)
	for _, test := range registration.Cases {
		if _, ok := parseRegisterRequest(test.Request); ok != test.Valid {
			t.Errorf("%s: got %t", test.Name, ok)
		}
	}
	for _, test := range admin.Cases {
		if test.RequestType != "invite" {
			continue // Recovery codes come later.
		}
		if _, _, ok := parseInviteRequest(test.Request); ok != test.Valid {
			t.Errorf("%s: got %t", test.Name, ok)
		}
	}
	if len(registration.Cases) == 0 || len(admin.Cases) == 0 {
		t.Error("no cases")
	}
}

// call sends a signed request and returns the status and the decoded answer.
func call(t *testing.T, handler http.Handler, now time.Time, as signer, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var content []byte
	if body != nil {
		var err error
		if content, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, target, bytes.NewReader(content))
	request.Header.Set("Authorization", as.authorize(t, now, method, publicURL+target, content))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var answer map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s %s: answer is not JSON: %q", method, target, response.Body)
	}
	return response.Code, answer
}

func registration(as signer, code, name string) map[string]any {
	return map[string]any{"invite_code": code, "pubkey": as.pubkey(), "nickname": name, "ncryptsec": testBackup, "mumble_secret": testSecret}
}

// TestFromFirstAdminToMember follows the way a new hub is really set up.
func TestFromFirstAdminToMember(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub := newTestHub(t, now)
	handler := newHandler(hub.server)
	anni, flo, ben := newSigner(1), newSigner(2), newSigner(3)
	const register, invites, users = "/api/v1/auth/register", "/api/v1/admin/invites", "/api/v1/admin/users"
	expect := func(step string, status, wantStatus int, answer map[string]any, want map[string]any) {
		t.Helper()
		if status != wantStatus {
			t.Fatalf("%s: got %d %v, want %d", step, status, answer, wantStatus)
		}
		for name, value := range want {
			if answer[name] != value {
				t.Errorf("%s: %s is %v, want %v", step, name, answer[name], value)
			}
		}
		if wantStatus >= 400 && len(answer) != 1 {
			t.Errorf("%s: the error says too much: %v", step, answer)
		}
	}
	failure := func(code string) map[string]any { return map[string]any{"error": code} }

	first, err := hub.store.CreateInvite(t.Context(), store.Host, store.NewInvite{ID: NewID("invite"), Code: NewInviteCode(), Role: "admin", Lifetime: time.Hour}, now)
	if err != nil {
		t.Fatal(err)
	}
	status, answer := call(t, handler, now, anni, "POST", register, registration(anni, first.Code, "Anni"))
	expect("first admin", status, 201, answer, map[string]any{"nickname": "Anni", "role": "admin", "active_pubkey": anni.pubkey(), "voice_status": "pending"})
	if len(answer) != 5 {
		t.Errorf("unexpected fields: %v", answer)
	}
	anniID := answer["user_id"]

	status, answer = call(t, handler, now, anni, "POST", invites, map[string]any{"role": "member"})
	expect("create invite", status, 201, answer, map[string]any{
		"role": "member", "status": "open", "created_by": anniID, "used_by": nil, "revoked_at": nil,
		"created_at": "2027-01-15T08:00:00Z", "expires_at": "2027-01-16T08:00:00Z",
	})
	code, inviteID := answer["code"].(string), answer["invite_id"].(string)

	status, answer = call(t, handler, now, flo, "POST", register, registration(flo, code, "anni"))
	expect("taken nickname", status, 409, answer, failure("registration_rejected"))
	status, answer = call(t, handler, now, ben, "POST", register, registration(flo, code, "Flo"))
	expect("signed by another key", status, 401, answer, failure("registration_rejected"))
	status, answer = call(t, handler, now, flo, "POST", register, registration(flo, "WRONG-CODE", "Flo"))
	expect("wrong invite", status, 401, answer, failure("registration_rejected"))
	status, answer = call(t, handler, now, flo, "POST", register, map[string]any{"nickname": "Flo"})
	expect("incomplete", status, 400, answer, failure("invalid_request"))
	status, answer = call(t, handler, now, flo, "POST", register, registration(flo, code, "Flo"))
	expect("member", status, 201, answer, map[string]any{"nickname": "Flo", "role": "member"})
	floID := answer["user_id"]
	status, answer = call(t, handler, now, ben, "POST", register, registration(ben, code, "Ben"))
	expect("used invite", status, 401, answer, failure("registration_rejected"))

	status, answer = call(t, handler, now, flo, "GET", "/api/v1/auth/me", nil)
	expect("member signs in", status, 200, answer, map[string]any{"user_id": floID, "role": "member"})
	for _, request := range [][2]string{{"GET", users}, {"GET", invites}, {"POST", invites}, {"POST", invites + "/" + inviteID + "/revoke"}} {
		status, answer = call(t, handler, now, flo, request[0], request[1], nil)
		expect("member at "+request[1], status, 403, answer, failure("admin_required"))
		status, answer = call(t, handler, now, ben, request[0], request[1], nil)
		expect("stranger at "+request[1], status, 401, answer, failure("authentication_required"))
	}

	status, answer = call(t, handler, now, anni, "GET", invites+"?status=used&limit=1", nil)
	expect("list", status, 200, answer, nil)
	list := answer["invites"].([]any)
	if len(list) != 1 || answer["next_after"] == nil {
		t.Fatalf("list: %v", answer)
	}
	for _, item := range list {
		if entry := item.(map[string]any); entry["status"] != "used" || entry["code"] != nil {
			t.Errorf("entry %v", entry)
		}
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?limit=x", "?limit=", "?limit=1&limit=2", "?status=lost", "?after=short", "?after=invite_unknown_1", "?a=%zz"} {
		status, answer = call(t, handler, now, anni, "GET", invites+query, nil)
		expect(query, status, 400, answer, failure("invalid_request"))
	}

	status, answer = call(t, handler, now, anni, "POST", invites+"/"+inviteID+"/revoke", nil)
	expect("revoke used", status, 409, answer, failure("code_already_used"))
	status, answer = call(t, handler, now, anni, "POST", invites+"/invite_unknown_1/revoke", nil)
	expect("revoke unknown", status, 404, answer, failure("invite_not_found"))
	status, answer = call(t, handler, now, anni, "POST", invites, map[string]any{"role": "admin", "expires_in_seconds": 300})
	expect("create admin invite", status, 201, answer, map[string]any{"role": "admin", "expires_at": "2027-01-15T08:05:00Z"})
	if answer["code"] == nil {
		t.Error("the code of a new admin invite is missing")
	}
	adminInvite := answer["invite_id"].(string)
	status, answer = call(t, handler, now, anni, "GET", invites+"?status=open", nil)
	expect("list open", status, 200, answer, nil)
	if entry := answer["invites"].([]any)[0].(map[string]any); entry["invite_id"] != adminInvite || entry["code"] != nil {
		t.Errorf("admin code is listed: %v", entry)
	}
	status, answer = call(t, handler, now, anni, "POST", invites+"/"+adminInvite+"/revoke", nil)
	expect("revoke", status, 200, answer, map[string]any{"status": "revoked", "code": nil, "revoked_at": "2027-01-15T08:00:00Z"})

	status, answer = call(t, handler, now, anni, "GET", users+"?q=FL", nil)
	expect("find a user", status, 200, answer, map[string]any{"next_after": nil})
	want := map[string]any{"user_id": floID, "nickname": "Flo", "role": "member", "active_pubkey": flo.pubkey(),
		"created_at": "2027-01-15T08:00:00Z", "last_seen_at": "2027-01-15T08:00:00Z"}
	if found := answer["users"].([]any); len(found) != 1 || !maps.Equal(found[0].(map[string]any), want) {
		t.Errorf("found %v, want %v", found, want)
	}
	status, answer = call(t, handler, now, anni, "GET", users+"?limit=1", nil)
	expect("first page", status, 200, answer, nil)
	firstID := answer["users"].([]any)[0].(map[string]any)["user_id"]
	if answer["next_after"] != firstID {
		t.Errorf("next_after is %v, want %v", answer["next_after"], firstID)
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?q=", "?q=a&q=b", "?q=%ff", "?q=" + strings.Repeat("a", 33), "?after=short", "?a=%zz"} {
		status, answer = call(t, handler, now, anni, "GET", users+query, nil)
		expect(query, status, 400, answer, failure("invalid_request"))
	}

	hub.exec("DROP TABLE invites")
	status, answer = call(t, handler, now, anni, "GET", invites, nil)
	expect("broken database", status, 503, answer, failure("admin_unavailable"))
	status, answer = call(t, handler, now, ben, "POST", register, registration(ben, code, "Benno"))
	expect("broken database", status, 503, answer, failure("registration_unavailable"))
}

func TestRegistrationIsRateLimited(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub := newTestHub(t, now)
	hub.now = func() time.Time { return now }
	handler := newHandler(hub.server)
	try := func(address string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader("{}"))
		request.RemoteAddr = address
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	for range 10 {
		if response := try("192.168.1.2:1000"); response.Code != 400 {
			t.Fatalf("got %d", response.Code)
		}
	}
	// Another port is still the same computer.
	if response := try("192.168.1.2:2000"); response.Code != 429 || response.Header().Get("Retry-After") != "6" || !strings.Contains(response.Body.String(), "rate_limited") {
		t.Errorf("got %d, retry after %q: %s", response.Code, response.Header().Get("Retry-After"), response.Body)
	}
	if response := try("192.168.1.3:1000"); response.Code != 400 {
		t.Errorf("another computer got %d", response.Code)
	}
	now = now.Add(6 * time.Second)
	if first, second := try("192.168.1.2:1000").Code, try("192.168.1.2:1000").Code; first != 400 || second != 429 {
		t.Errorf("after waiting: %d, %d", first, second)
	}
}

func TestLimiterForgetsOldAddresses(t *testing.T) {
	limit, now := newLimiter(1, time.Second), time.Unix(0, 0)
	for index := range 5000 {
		limit.take(string(rune(index)), now.Add(time.Duration(index)*time.Second))
	}
	if len(limit.attempts) > 1001 {
		t.Errorf("remembers %d addresses", len(limit.attempts))
	}
}

func TestInviteCodes(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){2}$`)
	seen := map[string]bool{}
	for range 1000 {
		code := NewInviteCode()
		if !pattern.MatchString(code) || !inviteCodePattern.MatchString(code) || seen[code] {
			t.Fatalf("bad or repeated code %q", code)
		}
		seen[code] = true
	}
	if id := NewID("invite"); !objectIDPattern.MatchString(id) {
		t.Errorf("bad ID %q", id)
	}
}
