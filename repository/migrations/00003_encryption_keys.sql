-- +goose Up
CREATE TABLE encryption_keys(
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    purpose UUID NOT NULL,
    external_ref TEXT,

    -- this key usage algorithm
    algorithm VARCHAR(100),
    status VARCHAR(100) NOT NULL default 'active',
    version INTEGER NOT NULL DEFAULT 1,

    encryption_count BIGINT NOT NULL DEFAULT 0,
    encryption_limit BIGINT NOT NULL DEFAULT 1000000,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (id)
);

CREATE TABLE key_envelope (
    id UUID PRIMARY KEY,
    key_id UUID NOT NULL REFERENCES encryption_keys(id),
    -- only if we store parent key
    wrapping_key_id UUID REFERENCES encryption_keys(id),

    type TEXT NOT NULL,
    parent_algorithm TEXT,
    format_version INTEGER NOT NULL DEFAULT 1,

    encrypted_payload BYTEA NOT NULL,
    parameters JSONB,


    -- required wrapping key link if symmetric type
    CHECK (
        type <> 'symmetric'
        OR wrapping_key_id IS NOT NULL
    ),
    -- required NULL wrapping key link if password or recovery type
    CHECK (
        -- array not contains type
        type <> ALL(ARRAY['password', 'recovery'])
            OR wrapping_key_id IS NULL
        )
);

CREATE INDEX idx_envelope_parent_id
    ON key_envelope(wrapping_key_id);

CREATE INDEX idx_envelope_key_id
    ON key_envelope(key_id);

-- +goose Down
DROP TABLE encryption_keys IF NOT EXISTS;
DROP TABLE key_envelope IF NOT EXISTS;
