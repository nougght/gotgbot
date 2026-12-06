package model

import (
	"encoding/json"
	"time"
	"uuid"
)

type (
	EncryptionKey struct {
		ID        uuid.UUID    `db:"id" json:"id,omitempty"`
		Purpose   KeyPurpose   `json:"purpose,omitempty"`
		Algorithm KeyAlgorithm `json:"algorithm,omitempty"`
		Status    KeyStatus    `json:"status,omitempty"`

		// not nil only if key stored external, must not have envelopes
		ExternalRef *string `json:"external_ref,omitempty"`

		Version         int            `json:"version,omitempty"`
		EncryptionCount uint64         `json:"encryption_count,omitempty"`
		EncryptionLimit uint64         `json:"encryption_limit,omitempty"`
		Envelopes       []*KeyEnvelope `json:"envelopes,omitempty"`

		CreatedAt time.Time `json:"created_at"`
	}

	KeyEnvelope struct {
		ID             uuid.UUID  `db:"id"`
		KeyID          uuid.UUID  `db:"key_id"`
		ProtectorKeyID *uuid.UUID `db:"protector_key_id"`

		Type          EnvelopeType `db:"type"`
		FormatVersion int          `db:"format_version"`

		EncryptedPayload []byte
		// nil if we have wrappingKeyID
		Parameters *json.RawMessage

		CreatedAt time.Time `db:"created_at"`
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
)
