# Release Manifest Signing Profile v1

Status: initial development (`0.1.0-dev.0`).

This document is normative for signing and verifying the manifest defined by
`schemas/release-manifest-v1.schema.json`.

The key words **MUST**, **MUST NOT**, and **SHOULD** are to be interpreted as described in
RFC 2119.

## Inputs

A signing operation receives:

- A manifest object without a signature property.
- The author's secp256k1 secret key.

A verification operation receives:

- The submitted manifest JSON bytes.
- The detached lowercase-hex signature.
- The expected x-only public key, which must equal the manifest's `signer_pubkey`.

Ownership, active-key status, release sequencing, yanks, and historical key trust are separate
server/client policy checks. A valid signature alone does not authorize publication.

## 1. Parse and validate

Verifiers MUST:

1. Decode the submitted manifest as UTF-8 JSON without a byte-order mark.
2. Reject malformed JSON, non-finite numbers, and duplicate object keys at every depth.
3. Validate the resulting object against `release-manifest-v1.schema.json` and the cross-field
   rules in [`validation/release-manifest.md`](../validation/release-manifest.md).
4. Require `signer_pubkey` to contain exactly 32 bytes encoded as 64 lowercase hexadecimal
   characters.

Implementations SHOULD perform these checks before expensive cryptographic work.

## 2. Canonicalize

Serialize the parsed manifest using **exact RFC 8785 JSON Canonicalization Scheme** rules:

- Object properties are sorted as RFC 8785 requires.
- Strings and numbers use RFC 8785 serialization; language-native "sorted JSON" is not a
  substitute.
- Output is UTF-8 with insignificant whitespace and no trailing newline.
- `manifest_sig` or any other detached signature field MUST NOT be added to the object.

For publishing and client-side release verification, the submitted JSON bytes MUST equal the
canonical bytes exactly. A semantically equivalent pretty-printed or reordered representation
is rejected as `noncanonical_json`; verifiers do not silently normalize and accept alternate
wire representations.

## 3. Domain-separated digest

The domain separator is the 28-byte ASCII string:

```text
miese.gg/release-manifest/v1
```

Compute exactly:

```text
canonical_bytes = RFC8785(manifest)
digest          = SHA256(ASCII("miese.gg/release-manifest/v1") || 0x00 || canonical_bytes)
```

`||` means byte concatenation. `0x00` is one zero byte. The resulting digest is 32 bytes.
The zero byte is not an ASCII `"0"` character, and the domain separator has no trailing newline.

## 4. Detached BIP-340 signature

- Sign the 32-byte digest using BIP-340 Schnorr signatures over secp256k1.
- The public key is the 32-byte x-only key encoded as 64 lowercase hex characters.
- The signature is 64 bytes encoded as 128 lowercase hex characters.
- Transport the signature separately as `manifest.sig`; never insert it into the signed object.
- Use a reviewed BIP-340 implementation. Implementations MUST NOT invent a substitute based on
  ECDSA, arbitrary-length message signing, or an unhashed JSON string.

Any valid BIP-340 signature is acceptable. The vector generator uses a deterministic library
configuration for reproducibility, but consumers are not required to reproduce identical
signatures and production signers may use fresh auxiliary randomness supported by their library.

## 5. Verification order

A conforming verifier applies these checks and rejects on the first failure:

1. UTF-8/JSON syntax and duplicate-key rejection.
2. Schema and cross-field semantic validation.
3. Exact RFC 8785 canonical-byte comparison.
4. Lowercase public-key and signature encoding validation.
5. Equality between the expected verification key and `signer_pubkey`.
6. Domain-separated digest computation and BIP-340 verification.
7. Authorization policy: active key, current game ownership, next `version_seq`, and release
   immutability.

The vector files use expected-error labels such as `duplicate_key`, `noncanonical_json`,
`invalid_public_key_encoding`, `invalid_signature_encoding`, and `signature_mismatch` to make
consumer outcomes precise. These are vector labels, not yet public HTTP error codes.

## Storage and historical releases

The hub stores the exact canonical manifest bytes and detached signature. Neither is modified
after publication. Key rotation or recovery does not re-sign historical manifests; old releases
retain their original `signer_pubkey`, and compromise handling is performed through key
revocation and release yanks.

## Golden vectors

`test-vectors/release-manifest-signing-v1.json` covers:

- A valid basic manifest.
- Valid Unicode, escaping, and fractional-second timestamps.
- Noncanonical whitespace and duplicate object keys.
- A tampered manifest and tampered signature.
- Wrong-domain and wrong-signing-key signatures.
- Uppercase signature and public-key encodings.

All secret keys in the vector file are synthetic test material. Consumers need only the public
key, submitted JSON, expected canonical bytes/digest, and signature to run verification tests.

Reproduce and validate with uv:

```bash
uv sync --frozen
uv run python tools/generate_release_manifest_vectors.py
uv run python tools/validate_release_manifest_vectors.py
```

The generator uses `rfc8785` and `embit`; it does not implement canonicalization or elliptic-
curve cryptography itself. Edit the generator rather than hand-editing generated signatures.
