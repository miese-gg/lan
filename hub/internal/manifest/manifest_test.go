package manifest

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

type vector struct {
	Name           string
	Valid          bool
	Manifest       json.RawMessage
	ExpectedErrors []string `json:"expected_errors"`
	ExpectedError  *string  `json:"expected_error"`
	PublicKey      string   `json:"public_key_hex"`
	Submitted      string   `json:"submitted_json"`
	Canonical      string   `json:"canonical_json"`
	Signature      string   `json:"signature_hex"`
}

func vectors(t *testing.T, name string) []vector {
	t.Helper()
	data, err := os.ReadFile("../../../spec/protocol/test-vectors/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases     []vector
		Separator string `json:"domain_separator_hex"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	if file.Separator != "" && file.Separator != hex.EncodeToString([]byte(domain)) {
		t.Errorf("domain separator is %s", file.Separator)
	}
	return file.Cases
}

func TestSharedStructure(t *testing.T) {
	for _, test := range vectors(t, "release-manifest-v1.json") {
		m, err := Parse(test.Manifest)
		if (err == nil) != test.Valid {
			t.Errorf("%s: got %v, want valid %t", test.Name, err, test.Valid)
		}
		if err == nil && len(m.Problems()) > 0 {
			t.Errorf("%s: %v", test.Name, m.Problems())
		}
	}
}

func TestSharedSemantics(t *testing.T) {
	for _, test := range vectors(t, "release-manifest-semantics-v1.json") {
		m, err := Parse(test.Manifest)
		if err != nil {
			t.Errorf("%s: %v", test.Name, err)
		} else if got := m.Problems(); !slices.Equal(got, test.ExpectedErrors) {
			t.Errorf("%s: got %v, want %v", test.Name, got, test.ExpectedErrors)
		}
	}
}

func TestSharedSignatures(t *testing.T) {
	for _, test := range vectors(t, "release-manifest-signing-v1.json") {
		_, err := Verify(test.Submitted, test.Signature, test.PublicKey)
		var want error
		if test.ExpectedError != nil {
			want = Reason(*test.ExpectedError)
		}
		if err != want {
			t.Errorf("%s: got %v, want %v", test.Name, err, want)
		}
		m, err := Parse(test.Manifest)
		if err != nil || string(m.Canonical()) != test.Canonical {
			t.Errorf("%s: canonical form differs (%v)", test.Name, err)
		}
	}
}

func TestCanonicalText(t *testing.T) {
	got := string(appendText(nil, "\x00\b\t\n\f\r\x1f \"\\/\x7f<&é😀\u2028"))
	if want := `"\u0000\b\t\n\f\r\u001f \"\\/` + "\x7f<&é😀\u2028" + `"`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestStrictStructure(t *testing.T) {
	valid := vectors(t, "release-manifest-signing-v1.json")[0].Canonical
	for name, change := range map[string][2]string{
		"text sequence":      {`"version_seq":1`, `"version_seq":"1"`},
		"zero sequence":      {`"version_seq":1`, `"version_seq":0`},
		"missing field":      {`"changelog_md":"initial LAN release",`, ``},
		"extra field":        {`"game_id"`, `"extra":1,"game_id"`},
		"impossible date":    {`2026-12-22T18`, `2026-13-22T18`},
		"unknown system":     {`"os":"linux"`, `"os":"amiga"`},
		"number as argument": {`"args":[]`, `"args":[1]`},
		"text as flag":       {`"executable":true`, `"executable":"true"`},
		"null launch":        {`"launch":{"args":[],"path":"quake3","working_dir":"."}`, `"launch":null`},
		"drive letter":       {`"path":"quake3"`, `"path":"c:quake3"`},
		"empty segment":      {`"path":"quake3"`, `"path":"a//b"`},
		"trailing slash":     {`"path":"quake3"`, `"path":"a/"`},
		"backslash":          {`"path":"quake3"`, `"path":"a\\b"`},
		"numeric directory":  {`"working_dir":"."`, `"working_dir":1`},
	} {
		if !strings.Contains(valid, change[0]) {
			t.Fatalf("%s: %q is not in the manifest", name, change[0])
		}
		if _, err := Parse([]byte(strings.Replace(valid, change[0], change[1], 1))); err != SchemaInvalid {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for _, text := range []string{"", "[]", "null", "1", `{"artifacts":[]}`} {
		if _, err := Parse([]byte(text)); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}
