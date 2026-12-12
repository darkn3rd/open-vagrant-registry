-- Portable across SQLite and PostgreSQL: TEXT ids (UUIDs), TEXT timestamps
-- (fixed-width UTC, see db.Time), BOOLEAN and BIGINT.

-- +goose Up
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE organizations (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE projects (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    UNIQUE (organization_id, name)
);

CREATE TABLE users (
    id         TEXT PRIMARY KEY,
    issuer     TEXT NOT NULL,
    subject    TEXT NOT NULL,
    email      TEXT NOT NULL DEFAULT '',
    name       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (issuer, subject)
);

-- role: owner | admin | contributor | viewer
CREATE TABLE memberships (
    organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role            TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    PRIMARY KEY (organization_id, user_id)
);

-- A service principal with project_id NULL acts on the whole organization.
CREATE TABLE service_principals (
    id              TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    project_id      TEXT REFERENCES projects(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    role            TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    UNIQUE (organization_id, name)
);

CREATE TABLE service_principal_keys (
    id                   TEXT PRIMARY KEY,
    service_principal_id TEXT NOT NULL REFERENCES service_principals(id) ON DELETE CASCADE,
    client_id            TEXT NOT NULL UNIQUE,
    secret_hash          TEXT NOT NULL,
    created_at           TEXT NOT NULL
);

-- kind: session (UI cookie) | access (bearer token from /oauth2/token)
CREATE TABLE access_tokens (
    id                   TEXT PRIMARY KEY,
    token_hash           TEXT NOT NULL UNIQUE,
    kind                 TEXT NOT NULL,
    user_id              TEXT REFERENCES users(id) ON DELETE CASCADE,
    service_principal_id TEXT REFERENCES service_principals(id) ON DELETE CASCADE,
    expires_at           TEXT NOT NULL,
    created_at           TEXT NOT NULL
);
CREATE INDEX access_tokens_expires ON access_tokens (expires_at);

CREATE TABLE registries (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    project_id      TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    region_provider TEXT NOT NULL DEFAULT '',
    region_region   TEXT NOT NULL DEFAULT '',
    description     TEXT NOT NULL DEFAULT '',
    activated       BOOLEAN NOT NULL,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);
CREATE INDEX registries_project ON registries (project_id);

CREATE TABLE boxes (
    id                TEXT PRIMARY KEY,
    registry_id       TEXT NOT NULL REFERENCES registries(id) ON DELETE CASCADE,
    name              TEXT NOT NULL,
    short_description TEXT NOT NULL DEFAULT '',
    description       TEXT NOT NULL DEFAULT '',
    is_private        BOOLEAN NOT NULL,
    downloads         BIGINT NOT NULL DEFAULT 0,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    UNIQUE (registry_id, name)
);

-- state: UNRELEASED | ACTIVE | REVOKED
CREATE TABLE versions (
    id          TEXT PRIMARY KEY,
    box_id      TEXT NOT NULL REFERENCES boxes(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    state       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    released_at TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (box_id, name)
);

CREATE TABLE providers (
    id         TEXT PRIMARY KEY,
    version_id TEXT NOT NULL REFERENCES versions(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (version_id, name)
);

-- download_url is set for externally hosted boxes; object_key for boxes
-- uploaded to blob storage. pending_object is a direct upload awaiting its
-- completion callback.
CREATE TABLE architectures (
    id                TEXT PRIMARY KEY,
    provider_id       TEXT NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    architecture_type TEXT NOT NULL,
    is_default        BOOLEAN NOT NULL,
    download_url      TEXT NOT NULL DEFAULT '',
    checksum          TEXT NOT NULL DEFAULT '',
    checksum_type     TEXT NOT NULL DEFAULT '',
    size              BIGINT NOT NULL DEFAULT 0,
    object_key        TEXT NOT NULL DEFAULT '',
    pending_object    TEXT NOT NULL DEFAULT '',
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    UNIQUE (provider_id, architecture_type)
);

-- +goose Down
DROP TABLE architectures;
DROP TABLE providers;
DROP TABLE versions;
DROP TABLE boxes;
DROP TABLE registries;
DROP TABLE access_tokens;
DROP TABLE service_principal_keys;
DROP TABLE service_principals;
DROP TABLE memberships;
DROP TABLE users;
DROP TABLE projects;
DROP TABLE organizations;
DROP TABLE settings;
