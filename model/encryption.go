package model

import (
	"encoding/json"
	"time"
	"uuid"
)

type (
	EncryptionKey struct {
		ID        uuid.UUID    `db:"id"`
		Purpose   KeyPurpose   `db:"purpose"`
		Algorithm KeyAlgorithm `db:"algorithm"`
		Status    KeyStatus    `db:"status"`

		// not nil only if key stored external, must not have envelopes
		ExternalRef *string `db:"external_ref"`

		Version         int            `db:"version"`
		EncryptionCount uint64         `db:"encryption_count"`
		EncryptionLimit uint64         `db:"encryption_limit"`
		Envelopes       []*KeyEnvelope `db:"-"`

		CreatedAt time.Time `db:"created_at"`
	}

	KeyEntry struct {
		ID        uuid.UUID
		Payload   []byte
		Algorithm KeyAlgorithm
		Purpose   KeyPurpose
		Status    KeyStatus
	}

	KeyEnvelope struct {
		ID             uuid.UUID  `db:"id"`
		KeyID          uuid.UUID  `db:"key_id"`
		ProtectorKeyID *uuid.UUID `db:"protector_key_id"`

		Type          EnvelopeType `db:"type"`
		FormatVersion int          `db:"format_version"`

		EncryptedPayload []byte `db:"encrypted_payload"`
		// nil if we have wrappingKeyID
		Parameters *json.RawMessage `db:"parameters"`

		//CreatedAt time.Time `db:"created_at"`
	}

	KeyFilter struct {
		IDs        []uuid.UUID
		Purposes   []KeyPurpose
		Algorithms []KeyAlgorithm
		Statuses   []KeyStatus

		ProtectorKeyID *uuid.UUID
		EnvelopeTypes  []EnvelopeType

		MinRemainingUses *uint64
		External         *bool

		Limit  int
		Offset int
	}

	KeyGraph struct {
		KeyID uuid.UUID
		Keys  map[uuid.UUID]*EncryptionKey
	}

	KeyPurpose   string
	KeyAlgorithm string
	KeyStatus    string

	EnvelopeType string

	AAD interface {
		Encode() []byte
	}
)

const (
	// using for encrypt another key in chain
	KeyPurposeKeyEncryption KeyPurpose = "key_encryption"
	// using for encrypt data
	KeyPurposeDataEncryption KeyPurpose = "data_encryption"

	KeyAlgorithmAES256GCM KeyAlgorithm = "aes_256_gcm"

	KeyStatusActive  KeyStatus = "active"
	KeyStatusRotated KeyStatus = "rotated"

	EnvelopeSymmetric EnvelopeType = "symmetric"
	EnvelopePassword  EnvelopeType = "password"
	EnvelopeRecovery  EnvelopeType = "recovery"

	//EnvelopeDevice    EnvelopeType = "device"
	//EnvelopeHPKE      EnvelopeType = "hpke"

	DefaultKeyCacheTTL = 5 * time.Minute
)

func AllEnvelopeTypes() []EnvelopeType {
	return []EnvelopeType{
		EnvelopeSymmetric,
		EnvelopePassword,
		EnvelopeRecovery,
	}
}
