package nickname

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	for name, want := range map[string]bool{
		"f": true, "flo-ä": true, "Flo_99": true, "ミエ😀": true, strings.Repeat("ä", 32): true,
		"": false, strings.Repeat("a", 33): false, "@flo": false, "a/b": false, `a\b`: false,
		"a b": false, " flo": false, "a\u00a0b": false, "a\nb": false, "a\x00b": false, "a\xffb": false,
	} {
		if got := Valid(name); got != want {
			t.Errorf("%q: got %t", name, got)
		}
	}
}

func TestKey(t *testing.T) {
	for _, pair := range [][2]string{{"Flo", "fLO"}, {"FLÖ", "flo\u0308"}, {"Weiß", "WEISS"}} {
		if Key(pair[0]) != Key(pair[1]) {
			t.Errorf("%q and %q differ", pair[0], pair[1])
		}
	}
	if Key("Flo") == Key("Flö") {
		t.Error("o and ö are equal")
	}
}
