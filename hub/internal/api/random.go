package api

import "crypto/rand"

// NewID returns an unguessable identifier such as invite_4SGR....
func NewID(prefix string) string { return prefix + "_" + rand.Text() }

// inviteAlphabet leaves out I, L, O, and U, which are easily misread.
const inviteAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewInviteCode returns 60 random bits in a form that can be typed, such as 7K2Q-9FXM-3BCD.
func NewInviteCode() string {
	random := make([]byte, 12)
	rand.Read(random) // never fails
	code := make([]byte, 0, 14)
	for index, value := range random {
		if index > 0 && index%4 == 0 {
			code = append(code, '-')
		}
		code = append(code, inviteAlphabet[value%32])
	}
	return string(code)
}
