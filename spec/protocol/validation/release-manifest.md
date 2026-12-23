# Release Manifest Semantic Validation v1

Apply these rules after JSON Schema validation succeeds and before signing, publishing, or
installing a release. JSON Schema validates structure; these rules validate relationships
between manifest values.

A consumer MUST reject a manifest if any rule fails. It may report the first failure or collect
multiple failures. The error identifiers below are stable **test-vector labels**, not public
HTTP error codes.

## Artifact targets

Each `(os, arch)` pair may occur at most once in `artifacts`.

- Failure: `duplicate_artifact_target`
- Artifact filenames may repeat across different targets.
- Target uniqueness does not require every supported OS/architecture to be present.

## File-path uniqueness

Paths are compared within each artifact after the JSON Schema relative-path checks.

1. Exact duplicate paths are forbidden.
   - Failure: `duplicate_file_path`
2. Paths must also be unique under a portable comparison key:
   - Split the path on `/`.
   - Apply Unicode NFC normalization to each segment.
   - Apply Unicode case-fold normalization to each segment.
   - Rejoin with `/`.
   - Failure: `case_insensitive_file_collision`

The portable key is only for collision detection. It MUST NOT change the path that is written
to disk. This conservative comparison prevents different manifest entries from overwriting one
another on common case-insensitive or normalization-insensitive filesystems.

## Launch target

For every artifact:

- `launch.path` must exactly equal a path in the signed `files` index.
  - Failure: `launch_file_missing`
- That file entry must have `executable: true`.
  - Failure: `launch_not_executable`

The executable flag describes install-time handling; it does not sandbox the launched program.

## Working directory

- `working_dir: "."` selects the installation root and is always valid.
- Any other working directory must be a directory implied by at least one signed file path
  beginning with `<working_dir>/`.
- Failure: `working_directory_missing`
- A file entry whose path exactly equals `working_dir` does not make it a directory.

The working directory need not be an ancestor of `launch.path`; both must still be confined to
the installation root by the relative-path schema.

## Raw artifacts

`format: "raw"` means the artifact bytes are exactly one installed file, not an archive.

- `files` must contain exactly one entry.
  - Failure: `raw_file_count`
- `launch.path` must equal that sole file's path.
  - Failure: `raw_launch_mismatch`
- Artifact `size` must equal the sole file's `size`.
  - Failure: `raw_size_mismatch`
- Artifact `sha256` must equal the sole file's `sha256`.
  - Failure: `raw_hash_mismatch`

For archive formats (`zip` and `tar.gz`), the artifact size/hash describe the archive and MUST
NOT be compared with individual extracted-file sizes/hashes.

## Archive contents and resource limits

Semantic manifest validation does not inspect archive bytes and does not prove that the signed
file index matches an archive. During installation, the client MUST:

- Extract only into staging using the safe-archive rules.
- Reject links, traversal, duplicate output paths, and other extraction escapes.
- Verify every extracted regular file against the signed index.
- Reject missing, additional, or changed files unless the installation format explicitly
  accounts for them in a later contract.

Maximum archive size, uncompressed size, file count, compression ratio, and extraction time are
**deployment limits**, not universal manifest-validity rules. Hub and client configurations may
set different limits and must report those failures separately.
