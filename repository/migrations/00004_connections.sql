-- +goose Up
CREATE TABLE connections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,

    provider TEXT NOT NULL,
    external_account_id TEXT NOT NULL,

    display_name TEXT NOT NULL,
    metadata JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE connection_credentials (
    connection_id UUID PRIMARY KEY
        REFERENCES connections(id) ON DELETE CASCADE,

    key_id UUID NOT NULL
        REFERENCES encryption_keys(id),
    auth_type TEXT NOT NULL,

    encrypted_payload BYTEA NOT NULL,

    version BIGINT NOT NULL DEFAULT 1,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- for user search
CREATE UNIQUE INDEX idx_connections_user_id
    ON connections(user_id, provider, external_account_id);

-- for search without user_id
CREATE INDEX idx_connections_provider_account
    ON connections(provider, external_account_id);

-- for encryptions
CREATE INDEX idx_connection_credentials_key_id
    ON connection_credentials(key_id);

-- +goose Down

DROP TABLE IF EXISTS connection_credentials;
DROP TABLE IF EXISTS connections;
