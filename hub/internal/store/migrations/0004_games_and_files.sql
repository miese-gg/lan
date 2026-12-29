CREATE TABLE games (
    id                  TEXT PRIMARY KEY,
    title               TEXT NOT NULL,
    description_md      TEXT NOT NULL,
    tags_json           TEXT NOT NULL,
    owner_user_id       TEXT NOT NULL REFERENCES users (id),
    created_at          INTEGER NOT NULL,
    yanked_at           INTEGER,
    yank_reason         TEXT,
    selected_release_id TEXT REFERENCES releases (id),
    -- Only meaningful together with a selected release.
    required            INTEGER NOT NULL DEFAULT 0 CHECK (required IN (0, 1)),
    CHECK ((yanked_at IS NULL) = (yank_reason IS NULL)),
    CHECK (required = 0 OR selected_release_id IS NOT NULL)
) STRICT;

CREATE TABLE releases (
    id            TEXT PRIMARY KEY,
    game_id       TEXT NOT NULL REFERENCES games (id),
    version       TEXT NOT NULL,
    version_seq   INTEGER NOT NULL,
    signer_pubkey TEXT NOT NULL,
    manifest_json TEXT NOT NULL,
    manifest_sig  TEXT NOT NULL,
    -- Copy of each artifact's os, arch, and size, so that lists need not read manifests.
    targets_json  TEXT NOT NULL,
    published_at  INTEGER NOT NULL,
    yanked_at     INTEGER,
    yank_reason   TEXT,
    UNIQUE (game_id, version),
    UNIQUE (game_id, version_seq),
    CHECK ((yanked_at IS NULL) = (yank_reason IS NULL))
) STRICT;

-- Complete files, stored as artifacts/<sha256> in the data folder.
CREATE TABLE artifacts (
    sha256            TEXT PRIMARY KEY,
    size              INTEGER NOT NULL,
    filename          TEXT NOT NULL,
    mime              TEXT NOT NULL,
    piece_sha256_json TEXT NOT NULL,
    created_at        INTEGER NOT NULL,
    -- Start of the waiting time before an unused file may be deleted.
    unused_since      INTEGER NOT NULL
) STRICT;

CREATE TABLE release_artifacts (
    release_id TEXT NOT NULL REFERENCES releases (id),
    sha256     TEXT NOT NULL REFERENCES artifacts (sha256),
    PRIMARY KEY (release_id, sha256)
) STRICT, WITHOUT ROWID;

CREATE INDEX release_artifacts_by_file ON release_artifacts (sha256);

-- Unfinished bytes are in uploads/<id> in the data folder. Only the first "offset" bytes count.
CREATE TABLE uploads (
    id              TEXT PRIMARY KEY,
    owner_user_id   TEXT NOT NULL REFERENCES users (id),
    expected_sha256 TEXT NOT NULL,
    expected_size   INTEGER NOT NULL,
    filename        TEXT NOT NULL,
    mime            TEXT NOT NULL,
    offset          INTEGER NOT NULL,
    status          TEXT NOT NULL CHECK (status IN ('receiving', 'awaiting_completion', 'complete', 'failed', 'expired')),
    expires_at      INTEGER NOT NULL
) STRICT;

CREATE INDEX uploads_by_content ON uploads (expected_sha256, owner_user_id);
CREATE INDEX uploads_by_expiry ON uploads (status, expires_at);
