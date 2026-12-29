package nip98

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

type vector struct {
	Name          string
	ExpectedError *string `json:"expected_error"`
	Authorization string
	ServerTime    int64 `json:"server_time"`
	Request       struct {
		Method, URL string
		BodyHex     *string `json:"body_hex"`
	}
	ExpectedEventID *string `json:"expected_event_id"`
}

func vectors(t *testing.T) []vector {
	t.Helper()
	data, err := os.ReadFile("../../../spec/protocol/test-vectors/nip98-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Cases []vector }
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	return file.Cases
}

func TestSharedVectors(t *testing.T) {
	for _, test := range vectors(t) {
		t.Run(test.Name, func(t *testing.T) {
			var want error
			if test.ExpectedError != nil {
				want = Reason(*test.ExpectedError)
			}
			// These two need the database and are tested in the api package.
			if want == Reason("replay") || want == Reason("key_not_active") {
				want = nil
			}
			var hash *[32]byte
			if test.Request.BodyHex != nil {
				body, err := hex.DecodeString(*test.Request.BodyHex)
				if err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(body)
				hash = &sum
			}
			event, err := Parse(test.Authorization)
			if err == nil {
				if event.ID != *test.ExpectedEventID {
					t.Errorf("event ID is %s", event.ID)
				}
				err = event.CheckRequest(time.Unix(test.ServerTime, 0), test.Request.Method, test.Request.URL, hash)
			}
			if err != want {
				t.Errorf("got %v, want %v", err, want)
			}
		})
	}
}

func TestStrictDecoding(t *testing.T) {
	valid := vectors(t)[0].Authorization
	token := strings.TrimPrefix(valid, "Nostr ")
	data, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	event := string(data)
	encode := func(json string) string { return "Nostr " + base64.StdEncoding.EncodeToString([]byte(json)) }
	replace := func(old, new string) string {
		if !strings.Contains(event, old) {
			t.Fatalf("%q is not in the event", old)
		}
		return encode(strings.Replace(event, old, new, 1))
	}
	for name, test := range map[string]struct {
		header string
		want   Reason
	}{
		"empty":                {"", InvalidHeader},
		"lowercase scheme":     {"nostr " + token, InvalidHeader},
		"other scheme":         {"Bearer " + token, InvalidHeader},
		"too long":             {"Nostr " + strings.Repeat("A", maxHeader+4), InvalidHeader},
		"second space":         {"Nostr  " + token, InvalidBase64},
		"line break":           {"Nostr " + token[:8] + "\n" + token[8:], InvalidBase64},
		"trailing data":        {encode(event + "{}"), InvalidJSON},
		"unfinished":           {encode(event[:len(event)-1]), InvalidJSON},
		"byte-order mark":      {encode("\ufeff" + event), InvalidJSON},
		"invalid UTF-8":        {replace(`"content":""`, "\"content\":\"\xff\""), InvalidJSON},
		"deep nesting":         {encode(strings.Repeat("[", 5000)), InvalidJSON},
		"list":                 {encode("[]"), SchemaInvalid},
		"null":                 {encode("null"), SchemaInvalid},
		"field in other case":  {replace(`"kind"`, `"Kind"`), SchemaInvalid},
		"extra field":          {replace(`{`, `{"extra":1,`), SchemaInvalid},
		"content":              {replace(`"content":""`, `"content":"x"`), SchemaInvalid},
		"text time":            {replace(`"created_at":1800000000`, `"created_at":"1800000000"`), SchemaInvalid},
		"negative time":        {replace(`"created_at":1800000000`, `"created_at":-1`), SchemaInvalid},
		"exponent time":        {replace(`"created_at":1800000000`, `"created_at":18e8`), SchemaInvalid},
		"huge time":            {replace(`"created_at":1800000000`, `"created_at":9007199254740992`), SchemaInvalid},
		"other signed content": {replace(`"GET"`, `"PUT"`), EventIDMismatch},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(test.header); !errors.Is(err, test.want) {
				t.Errorf("got %v, want %v", err, test.want)
			}
		})
	}
}
