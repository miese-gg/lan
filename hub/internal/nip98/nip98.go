// Package nip98 checks signed HTTP requests as defined in auth/nip98.md of the spec
// repository. Replay protection and key status need the database and are checked elsewhere.
package nip98

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"

	"github.com/miese-gg/lan/hub/internal/strictjson"
)

// Reason says why a request was rejected. It is for logs and tests; clients only learn that
// authentication failed. The values are the labels used by the shared test vectors.
type Reason string

func (r Reason) Error() string { return string(r) }

const (
	InvalidHeader        Reason = "invalid_authorization"
	InvalidBase64        Reason = "invalid_base64"
	InvalidJSON          Reason = "invalid_json"
	DuplicateKey         Reason = "duplicate_key"
	SchemaInvalid        Reason = "schema_invalid"
	EventIDMismatch      Reason = "event_id_mismatch"
	InvalidSignature     Reason = "invalid_signature"
	TimestampOutOfWindow Reason = "timestamp_out_of_window"
	UnexpectedTag        Reason = "unexpected_tag"
	TagCardinality       Reason = "tag_cardinality"
	URLMismatch          Reason = "url_mismatch"
	MethodMismatch       Reason = "method_mismatch"
	MissingPayload       Reason = "missing_payload"
	UnexpectedPayload    Reason = "unexpected_payload"
	PayloadMismatch      Reason = "payload_mismatch"
)

const (
	eventKind = 27235
	// Window is how far the signing time may differ from the hub's clock, in seconds.
	Window = 60
	// maxHeader leaves ample room for the longest allowed URL.
	maxHeader = 32 << 10
)

// Event is a signed event whose ID and signature have been verified.
type Event struct {
	ID        string
	PubKey    string
	CreatedAt int64
	tags      [][2]string
}

// Parse decodes an Authorization header and verifies the event's ID and signature.
func Parse(header string) (Event, error) {
	token, found := strings.CutPrefix(header, "Nostr ")
	if !found || len(token) > maxHeader {
		return Event{}, InvalidHeader
	}
	decoded, err := base64.StdEncoding.DecodeString(token)
	// Encoding again also rejects line breaks and unused bits, which the decoder ignores.
	if err != nil || base64.StdEncoding.EncodeToString(decoded) != token {
		return Event{}, InvalidBase64
	}
	value, err := strictjson.Decode(decoded)
	if errors.Is(err, strictjson.ErrDuplicateKey) {
		return Event{}, DuplicateKey
	}
	if err != nil {
		return Event{}, InvalidJSON
	}
	event, signature, ok := eventFrom(value)
	if !ok {
		return Event{}, SchemaInvalid
	}
	digest := sha256.Sum256(event.serialize())
	if hex.EncodeToString(digest[:]) != event.ID {
		return Event{}, EventIDMismatch
	}
	if !verify(event.PubKey, signature, digest[:]) {
		return Event{}, InvalidSignature
	}
	return event, nil
}

// CheckRequest requires that the event was signed recently for exactly this request.
// bodyHash is the SHA-256 of the raw body, or nil if the request has no body.
func (e Event) CheckRequest(now time.Time, method, url string, bodyHash *[sha256.Size]byte) error {
	signedHash, err := e.CheckTarget(now, method, url)
	switch {
	case err != nil:
		return err
	case bodyHash == nil && e.HasPayload():
		return UnexpectedPayload
	case bodyHash != nil && !e.HasPayload():
		return MissingPayload
	case bodyHash != nil && signedHash != hex.EncodeToString(bodyHash[:]):
		return PayloadMismatch
	}
	return nil
}

// CheckTarget checks everything except the body and returns the body hash that was signed, or
// "" if there is none. Large bodies can then be compared while they are being read.
func (e Event) CheckTarget(now time.Time, method, url string) (signedHash string, err error) {
	if difference := now.Unix() - e.CreatedAt; difference > Window || difference < -Window {
		return "", TimestampOutOfWindow
	}
	values := map[string][]string{}
	for _, tag := range e.tags {
		switch tag[0] {
		case "u", "method", "payload", "nonce":
			values[tag[0]] = append(values[tag[0]], tag[1])
		default:
			return "", UnexpectedTag
		}
	}
	urls, methods, payloads := values["u"], values["method"], values["payload"]
	if len(urls) != 1 || len(methods) != 1 || len(payloads) > 1 || len(values["nonce"]) > 1 {
		return "", TagCardinality
	}
	if urls[0] != url {
		return "", URLMismatch
	}
	switch methods[0] {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		return "", MethodMismatch
	}
	if methods[0] != method {
		return "", MethodMismatch
	}
	if len(payloads) == 1 {
		signedHash = payloads[0]
	}
	return signedHash, nil
}

// HasPayload reports whether the event signs a request body.
func (e Event) HasPayload() bool {
	for _, tag := range e.tags {
		if tag[0] == "payload" {
			return true
		}
	}
	return false
}

func verify(pubkey, signature string, digest []byte) bool {
	// Both strings are known to be hex of the right length.
	keyBytes, _ := hex.DecodeString(pubkey)
	signatureBytes, _ := hex.DecodeString(signature)
	key, err := schnorr.ParsePubKey(keyBytes)
	if err != nil {
		return false
	}
	parsed, err := schnorr.ParseSignature(signatureBytes)
	return err == nil && parsed.Verify(digest, key)
}

// eventFrom applies schemas/nip98-event-v1.schema.json.
func eventFrom(value any) (event Event, signature string, ok bool) {
	object, isObject := value.(map[string]any)
	if !isObject || len(object) != 7 {
		return Event{}, "", false
	}
	// Missing fields yield nil, which fails every check below.
	id, idOK := lowerHex(object["id"], 64)
	pubkey, pubkeyOK := lowerHex(object["pubkey"], 64)
	signature, signatureOK := lowerHex(object["sig"], 128)
	createdAt, timeOK := strictjson.Integer(object["created_at"])
	kind, kindOK := strictjson.Integer(object["kind"])
	content, contentOK := object["content"].(string)
	list, listOK := object["tags"].([]any)
	if !idOK || !pubkeyOK || !signatureOK || !timeOK || !kindOK || !contentOK || !listOK ||
		kind != eventKind || content != "" || len(list) < 2 || len(list) > 16 {
		return Event{}, "", false
	}
	event = Event{ID: id, PubKey: pubkey, CreatedAt: createdAt}
	for _, item := range list {
		pair, isList := item.([]any)
		if !isList || len(pair) != 2 {
			return Event{}, "", false
		}
		name, nameOK := pair[0].(string)
		text, textOK := pair[1].(string)
		if !nameOK || !textOK || name == "" || utf8.RuneCountInString(name) > 64 || utf8.RuneCountInString(text) > 4096 {
			return Event{}, "", false
		}
		event.tags = append(event.tags, [2]string{name, text})
	}
	return event, signature, true
}

func lowerHex(value any, length int) (string, bool) {
	text, ok := value.(string)
	return text, ok && len(text) == length && strings.Trim(text, "0123456789abcdef") == ""
}

// serialize returns the NIP-01 bytes that the event ID is the hash of.
func (e Event) serialize() []byte {
	var out bytes.Buffer
	out.WriteString(`[0,"` + e.PubKey + `",` + strconv.FormatInt(e.CreatedAt, 10) + `,` + strconv.Itoa(eventKind) + `,[`)
	for index, tag := range e.tags {
		if index > 0 {
			out.WriteByte(',')
		}
		out.WriteString(`["` + escaper.Replace(tag[0]) + `","` + escaper.Replace(tag[1]) + `"]`)
	}
	out.WriteString(`],""]`)
	return out.Bytes()
}

// escaper replaces exactly the characters that NIP-01 lists.
var escaper = strings.NewReplacer(
	`"`, `\"`, `\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`, "\b", `\b`, "\f", `\f`,
)
