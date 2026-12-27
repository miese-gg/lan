// Package nip49 checks the structure of password-encrypted key backups. The hub cannot decrypt
// them and never learns whether the password or the key inside is right.
package nip49

import "github.com/btcsuite/btcd/btcutil/bech32"

const (
	version    = 2
	payloadLen = 1 + 1 + 16 + 24 + 1 + 48 // version, cost, salt, nonce, key security, ciphertext
	costIndex  = 1
	flagIndex  = 1 + 1 + 16 + 24
	// A lower cost makes passwords easy to guess; a higher one needs gigabytes of memory.
	minCost = 16
	maxCost = 22
)

// Valid reports whether text is a complete lowercase ncryptsec with supported parameters.
func Valid(text string) bool {
	prefix, words, kind, err := bech32.DecodeNoLimitWithVersion(text)
	if err != nil || prefix != "ncryptsec" || kind != bech32.Version0 || text[0] != 'n' {
		return false
	}
	payload, err := bech32.ConvertBits(words, 5, 8, false)
	return err == nil && len(payload) == payloadLen && payload[0] == version &&
		payload[costIndex] >= minCost && payload[costIndex] <= maxCost && payload[flagIndex] <= 2
}
