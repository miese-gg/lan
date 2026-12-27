package strictjson

import (
	"errors"
	"strings"
	"testing"
)

func TestObject(t *testing.T) {
	for text, want := range map[string]error{
		`{"a":1}`:                  nil,
		`{"a":1,"b":[{"c":null}]}`: nil,
		`{"b":1}`:                  ErrInvalid,
		`{"a":1,"c":1}`:            ErrInvalid,
		`{"A":1}`:                  ErrInvalid,
		`{"a":1,"a":1}`:            ErrDuplicateKey,
		`{"a":{"x":1,"x":2}}`:      ErrDuplicateKey,
		`{"a":1}{}`:                ErrInvalid,
		`{"a":1`:                   ErrInvalid,
		`{"a":1,}`:                 ErrInvalid,
		`[1]`:                      ErrInvalid,
		``:                         ErrInvalid,
		"{\"a\":\"\xff\"}":         ErrInvalid,
		`{"a":` + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + `}`: ErrInvalid,
	} {
		if _, err := Object([]byte(text), []string{"a"}, []string{"b"}); !errors.Is(err, want) {
			t.Errorf("%.40s: got %v, want %v", text, err, want)
		}
	}
}

func TestInteger(t *testing.T) {
	for text, want := range map[string]bool{
		"0": true, "300": true, "9007199254740991": true,
		"9007199254740992": false, "-1": false, "1.0": false, "1e3": false, `"1"`: false, "null": false,
	} {
		value, err := Decode([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := Integer(value); ok != want {
			t.Errorf("%s: got %t", text, ok)
		}
	}
}
