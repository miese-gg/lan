package nip49

import (
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcutil/bech32"
)

// official is the decryption test vector published in NIP-49.
const official = "ncryptsec1qgg9947rlpvqu76pj5ecreduf9jxhselq2nae2kghhvd5g7dgjtcxfqtd67p9m0w57lspw8gsq6yphnm8623nsl8xn9j4jdzz84zm3frztj3z7s35vpzmqf6ksu8r89qk5z2zxfmu5gv8th8wclt0h4p"

func TestValid(t *testing.T) {
	_, words, err := bech32.DecodeNoLimit(official)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := bech32.ConvertBits(words, 5, 8, false)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(prefix string, change func([]byte) []byte) string {
		words, err := bech32.ConvertBits(change(append([]byte{}, payload...)), 8, 5, true)
		if err != nil {
			t.Fatal(err)
		}
		text, err := bech32.Encode(prefix, words)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	set := func(index int, value byte) func([]byte) []byte {
		return func(data []byte) []byte { data[index] = value; return data }
	}
	same := func(data []byte) []byte { return data }
	last := official[len(official)-1:]
	for name, test := range map[string]struct {
		text string
		want bool
	}{
		"official":        {official, true},
		"encoded again":   {encode("ncryptsec", same), true},
		"highest cost":    {encode("ncryptsec", set(1, 22)), true},
		"excessive cost":  {encode("ncryptsec", set(1, 23)), false},
		"weak cost":       {encode("ncryptsec", set(1, 15)), false},
		"old version":     {encode("ncryptsec", set(0, 1)), false},
		"unknown flag":    {encode("ncryptsec", set(42, 3)), false},
		"too short":       {encode("ncryptsec", func(data []byte) []byte { return data[:90] }), false},
		"too long":        {encode("ncryptsec", func(data []byte) []byte { return append(data, 0) }), false},
		"plain key":       {encode("nsec", func(data []byte) []byte { return data[:32] }), false},
		"wrong character": {strings.TrimSuffix(official, last) + "q", false},
		"uppercase":       {strings.ToUpper(official), false},
		"empty":           {"", false},
	} {
		if got := Valid(test.text); got != test.want {
			t.Errorf("%s: got %t", name, got)
		}
	}
}
