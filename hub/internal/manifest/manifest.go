// Package manifest reads and verifies signed release manifests as defined in the spec
// repository: schemas/release-manifest-v1.schema.json, validation/release-manifest.md, and
// signing/release-manifest.md.
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/miese-gg/lan/hub/internal/strictjson"
)

// Reason says why a manifest was rejected. The values are the labels of the shared vectors.
type Reason string

func (r Reason) Error() string { return string(r) }

const (
	InvalidJSON              Reason = "invalid_json"
	DuplicateKey             Reason = "duplicate_key"
	SchemaInvalid            Reason = "schema_invalid"
	SemanticInvalid          Reason = "semantic_invalid"
	Noncanonical             Reason = "noncanonical_json"
	InvalidPubkeyEncoding    Reason = "invalid_public_key_encoding"
	SignerMismatch           Reason = "signer_mismatch"
	InvalidSignatureEncoding Reason = "invalid_signature_encoding"
	SignatureMismatch        Reason = "signature_mismatch"
)

const (
	domain    = "miese.gg/release-manifest/v1"
	pieceSize = 4 << 20
	clientID  = "@miese-client"
)

type Manifest struct {
	GameID       string
	Version      string
	Seq          int64
	SignerPubkey string
	Artifacts    []Artifact

	value map[string]any
}

type Artifact struct {
	OS         string
	Arch       string
	Format     string
	Size       int64
	SHA256     string
	Pieces     []string
	LaunchPath string
	WorkingDir string
	Files      []File
}

type File struct {
	Path       string
	Size       int64
	SHA256     string
	Executable bool
}

// Verify accepts exactly the canonical text of a valid manifest that pubkey signed.
func Verify(text, signature, pubkey string) (Manifest, error) {
	m, err := Parse([]byte(text))
	if err != nil {
		return Manifest{}, err
	}
	if len(m.Problems()) > 0 {
		return Manifest{}, SemanticInvalid
	}
	if string(m.Canonical()) != text {
		return Manifest{}, Noncanonical
	}
	if !isHex(pubkey, 64) {
		return Manifest{}, InvalidPubkeyEncoding
	}
	if m.SignerPubkey != pubkey {
		return Manifest{}, SignerMismatch
	}
	if !isHex(signature, 128) {
		return Manifest{}, InvalidSignatureEncoding
	}
	keyBytes, _ := hex.DecodeString(pubkey)
	signatureBytes, _ := hex.DecodeString(signature)
	key, err := schnorr.ParsePubKey(keyBytes)
	if err != nil {
		return Manifest{}, SignatureMismatch
	}
	parsed, err := schnorr.ParseSignature(signatureBytes)
	digest := sha256.Sum256(append([]byte(domain+"\x00"), text...))
	if err != nil || !parsed.Verify(digest[:], key) {
		return Manifest{}, SignatureMismatch
	}
	return m, nil
}

// Sign turns a manifest into its canonical text and signs it. The content must name the key's
// public part as its signer.
func Sign(content any, key *btcec.PrivateKey) (m Manifest, text, signature string, err error) {
	data, err := json.Marshal(content)
	if err != nil {
		return Manifest{}, "", "", err
	}
	if m, err = Parse(data); err != nil {
		return Manifest{}, "", "", err
	}
	text = string(m.Canonical())
	digest := sha256.Sum256([]byte(domain + "\x00" + text))
	signed, err := schnorr.Sign(key, digest[:])
	if err != nil {
		return Manifest{}, "", "", err
	}
	signature = hex.EncodeToString(signed.Serialize())
	m, err = Verify(text, signature, hex.EncodeToString(schnorr.SerializePubKey(key.PubKey())))
	return m, text, signature, err
}

var (
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	slugPattern    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	timePattern    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?Z$`)
)

// Parse applies the JSON Schema.
func Parse(data []byte) (Manifest, error) {
	value, err := strictjson.Decode(data)
	if errors.Is(err, strictjson.ErrDuplicateKey) {
		return Manifest{}, DuplicateKey
	}
	if err != nil {
		return Manifest{}, InvalidJSON
	}
	r := reader{ok: true}
	root := r.object(value, "manifest_version", "game_id", "version", "version_seq", "created_at", "signer_pubkey", "changelog_md", "artifacts")
	m := Manifest{
		GameID:       r.text(root["game_id"], 64),
		Version:      r.text(root["version"], 64),
		Seq:          r.integer(root["version_seq"], 1),
		SignerPubkey: r.hash(root["signer_pubkey"]),
		value:        root,
	}
	createdAt := r.text(root["created_at"], 100)
	_, timeError := time.Parse(time.RFC3339, createdAt)
	r.text(root["changelog_md"], 100000)
	r.require(r.integer(root["manifest_version"], 1) == 1 && (m.GameID == clientID || slugPattern.MatchString(m.GameID)) &&
		versionPattern.MatchString(m.Version) && timePattern.MatchString(createdAt) && timeError == nil)
	for _, item := range r.list(root["artifacts"], 1, 0) {
		m.Artifacts = append(m.Artifacts, r.artifact(item))
	}
	if !r.ok {
		return Manifest{}, SchemaInvalid
	}
	return m, nil
}

// reader collects typed values and remembers whether anything was wrong.
type reader struct{ ok bool }

func (r *reader) require(condition bool) { r.ok = r.ok && condition }

// object requires exactly the given fields.
func (r *reader) object(value any, fields ...string) map[string]any {
	object, isObject := value.(map[string]any)
	r.require(isObject && len(object) == len(fields))
	for _, name := range fields {
		_, exists := object[name]
		r.require(exists)
	}
	return object
}

// list requires unique items if every item is an object, as the schema does.
func (r *reader) list(value any, minimum, maximum int) []any {
	list, isList := value.([]any)
	r.require(isList && len(list) >= minimum && (maximum == 0 || len(list) <= maximum))
	seen := map[string]bool{}
	for _, item := range list {
		if _, isObject := item.(map[string]any); isObject {
			text := string(appendCanonical(nil, item))
			r.require(!seen[text])
			seen[text] = true
		}
	}
	return list
}

func (r *reader) text(value any, maximum int) string {
	text, isText := value.(string)
	r.require(isText && utf8.RuneCountInString(text) <= maximum)
	return text
}

func (r *reader) integer(value any, minimum int64) int64 {
	number, isInteger := strictjson.Integer(value)
	r.require(isInteger && number >= minimum)
	return number
}

func (r *reader) hash(value any) string {
	text := r.text(value, 64)
	r.require(isHex(text, 64))
	return text
}

func (r *reader) oneOf(value any, allowed ...string) string {
	text := r.text(value, 64)
	r.require(slices.Contains(allowed, text))
	return text
}

func (r *reader) path(value any) string {
	path := r.text(value, 512)
	valid := path != "" && !(len(path) >= 2 && path[1] == ':' && isLetter(path[0]))
	for segment := range strings.SplitSeq(path, "/") {
		valid = valid && segment != "" && segment != "." && segment != ".."
	}
	r.require(valid && !strings.ContainsFunc(path, func(c rune) bool { return c < 0x20 || c == '\\' }))
	return path
}

func (r *reader) artifact(value any) Artifact {
	object := r.object(value, "os", "arch", "filename", "format", "size", "sha256", "piece_sha256", "launch", "files")
	a := Artifact{
		OS:     r.oneOf(object["os"], "windows", "linux", "macos"),
		Arch:   r.oneOf(object["arch"], "x86_64", "aarch64"),
		Format: r.oneOf(object["format"], "zip", "tar.gz", "raw"),
		Size:   r.integer(object["size"], 1),
		SHA256: r.hash(object["sha256"]),
	}
	filename := r.text(object["filename"], 255)
	r.require(filename != "" && !strings.ContainsFunc(filename, func(c rune) bool { return c < 0x20 || c == '/' || c == '\\' }))
	for _, piece := range r.list(object["piece_sha256"], 1, 0) {
		a.Pieces = append(a.Pieces, r.hash(piece))
	}
	launch := r.object(object["launch"], "path", "args", "working_dir")
	a.LaunchPath = r.path(launch["path"])
	if a.WorkingDir, _ = launch["working_dir"].(string); a.WorkingDir != "." {
		r.path(launch["working_dir"])
	}
	for _, argument := range r.list(launch["args"], 0, 64) {
		r.text(argument, 1024)
	}
	for _, item := range r.list(object["files"], 1, 0) {
		file := r.object(item, "path", "size", "sha256", "executable")
		executable, isBool := file["executable"].(bool)
		r.require(isBool)
		a.Files = append(a.Files, File{r.path(file["path"]), r.integer(file["size"], 0), r.hash(file["sha256"]), executable})
	}
	return a
}

func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }

func isHex(text string, length int) bool {
	return len(text) == length && strings.Trim(text, "0123456789abcdef") == ""
}

// Problems applies the rules between values that a schema cannot express. Each label appears
// once, in the order of discovery.
func (m Manifest) Problems() []string {
	problems := []string{}
	reject := func(found bool, label string) {
		if found && !slices.Contains(problems, label) {
			problems = append(problems, label)
		}
	}
	targets := map[[2]string]bool{}
	for _, a := range m.Artifacts {
		target := [2]string{a.OS, a.Arch}
		reject(targets[target], "duplicate_artifact_target")
		targets[target] = true

		files, keys := map[string]File{}, map[string]bool{}
		for _, file := range a.Files {
			if _, exists := files[file.Path]; exists {
				reject(true, "duplicate_file_path")
				continue
			}
			files[file.Path] = file
			reject(!portable(file.Path), "nonportable_file_path")
			key := portableKey(file.Path)
			reject(keys[key], "case_insensitive_file_collision")
			keys[key] = true
		}
		for key := range keys {
			for index, character := range key {
				reject(character == '/' && keys[key[:index]], "file_directory_conflict")
			}
		}

		launch, exists := files[a.LaunchPath]
		reject(!exists, "launch_file_missing")
		reject(exists && !launch.Executable, "launch_not_executable")
		inside := a.WorkingDir == "."
		for path := range files {
			inside = inside || strings.HasPrefix(path, a.WorkingDir+"/")
		}
		reject(!inside, "working_directory_missing")

		if a.Format == "raw" {
			if only := a.Files[0]; len(a.Files) != 1 {
				reject(true, "raw_file_count")
			} else {
				reject(a.LaunchPath != only.Path, "raw_launch_mismatch")
				reject(a.Size != only.Size, "raw_size_mismatch")
				reject(a.SHA256 != only.SHA256, "raw_hash_mismatch")
			}
		}
		count := int64(len(a.Pieces))
		reject(count != (a.Size-1)/pieceSize+1, "piece_count_mismatch")
		reject(count == 1 && a.Size <= pieceSize && a.Pieces[0] != a.SHA256, "piece_hash_mismatch")
	}
	return problems
}

// portableKey is equal for paths that some file systems treat as the same.
func portableKey(path string) string {
	return cases.Fold().String(norm.NFC.String(path))
}

var reservedName = regexp.MustCompile(`^(?:CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|(?:COM|LPT)[1-9¹²³])$`)

// portable reports whether every part of the path is a usable file name on all systems.
func portable(path string) bool {
	for segment := range strings.SplitSeq(path, "/") {
		stem, _, _ := strings.Cut(segment, ".")
		if strings.ContainsAny(segment, `<>:"|?*`) || strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") ||
			reservedName.MatchString(strings.ToUpper(strings.TrimRight(stem, " "))) {
			return false
		}
	}
	return true
}

// Canonical returns the RFC 8785 form. A valid manifest has only integers and ASCII field
// names, so the difficult parts of that standard do not occur.
func (m Manifest) Canonical() []byte { return appendCanonical(nil, m.value) }

func appendCanonical(out []byte, value any) []byte {
	switch value := value.(type) {
	case map[string]any:
		names := make([]string, 0, len(value))
		for name := range value {
			names = append(names, name)
		}
		slices.Sort(names)
		out = append(out, '{')
		for index, name := range names {
			if index > 0 {
				out = append(out, ',')
			}
			out = append(appendText(out, name), ':')
			out = appendCanonical(out, value[name])
		}
		return append(out, '}')
	case []any:
		out = append(out, '[')
		for index, item := range value {
			if index > 0 {
				out = append(out, ',')
			}
			out = appendCanonical(out, item)
		}
		return append(out, ']')
	case string:
		return appendText(out, value)
	case json.Number:
		return append(out, value.String()...)
	case bool:
		if value {
			return append(out, "true"...)
		}
		return append(out, "false"...)
	}
	return append(out, "null"...)
}

func appendText(out []byte, text string) []byte {
	const digits = "0123456789abcdef"
	out = append(out, '"')
	for index := range len(text) {
		switch c := text[index]; c {
		case '"', '\\':
			out = append(out, '\\', c)
		case '\b':
			out = append(out, `\b`...)
		case '\t':
			out = append(out, `\t`...)
		case '\n':
			out = append(out, `\n`...)
		case '\f':
			out = append(out, `\f`...)
		case '\r':
			out = append(out, `\r`...)
		default:
			if c < 0x20 {
				out = append(out, '\\', 'u', '0', '0', digits[c>>4], digits[c&15])
			} else {
				out = append(out, c)
			}
		}
	}
	return append(out, '"')
}
