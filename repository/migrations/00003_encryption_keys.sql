-- +goose Up
CREATE TABLE encryption_keys(
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    purpose VARCHAR(100) NOT NULL,
    external_ref TEXT,

    -- this key usage algorithm
    algorithm VARCHAR(100),
    status VARCHAR(100) NOT NULL default 'active',
    version INTEGER NOT NULL DEFAULT 1,

    encryption_count BIGINT NOT NULL DEFAULT 0,
    encryption_limit BIGINT NOT NULL DEFAULT 10000000,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (id)
);

CREATE TABLE key_envelopes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    key_id UUID NOT NULL REFERENCES encryption_keys(id),
    -- only if we store parent key
    protector_key_id UUID REFERENCES encryption_keys(id),

    type TEXT NOT NULL,
    format_version INTEGER NOT NULL DEFAULT 1,

    encrypted_payload BYTEA NOT NULL,
    parameters JSONB,


    -- required wrapping key link if symmetric type
    CHECK (
        type <> 'symmetric'
        OR protector_key_id IS NOT NULL
    ),
    -- required NULL wrapping key link if password or recovery type
    CHECK (
        -- array not contains type
        type <> ALL(ARRAY['password', 'recovery'])
            OR protector_key_id IS NULL
        )
);

CREATE INDEX idx_envelope_parent_id
    ON key_envelopes(protector_key_id);

CREATE INDEX idx_envelope_key_id
    ON key_envelopes(key_id);

-- +goose Down
DROP TABLE IF EXISTS key_envelopes;
DROP TABLE IF EXISTS encryption_keys;
