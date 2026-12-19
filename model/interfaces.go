package model

import (
	"context"
	"uuid"
)

type (
	KeyRepository interface {
		Create(ctx context.Context, key *EncryptionKey) error

		GetByID(ctx context.Context, keyID uuid.UUID) (*EncryptionKey, error)
		//GetByIDs(ctx context.Context, keyIDs uuid.UUID) ([]*EncryptionKey, error)

		//GetKeyGraph(ctx context.Context, keyID uuid.UUID) (*KeyGraph, error)

		AddEnvelope(
			ctx context.Context,
			envelope *KeyEnvelope,
		) error

		//DeleteEnvelope(
		//	ctx context.Context,
		//	id uuid.UUID,
		//) error

		//UpdateStatus(
		//	ctx context.Context,
		//	id uuid.UUID,
		//	status KeyStatus,
		//) error

		ReserveUsage(
			ctx context.Context,
			id uuid.UUID,
			count uint64,
		) error
	}

	KeyManager interface {
		ResolveKeyEntry(ctx context.Context, keyID uuid.UUID) (res *KeyEntry, err error)
		ResolveExternalKey(ctx context.Context, externalRef string) (*KeyEntry, error)
		GetOrCreateIntermediateKey(ctx context.Context, parentKeyID uuid.UUID) (*KeyEntry, error)
		UnwrapKey(ctx context.Context, parentKey *KeyEntry, encryptedPayload []byte, aad []byte) ([]byte, error)
		WrapKey(ctx context.Context, parentKey *KeyEntry, payload []byte, aad []byte) ([]byte, error)
		NewKeyWithParent(ctx context.Context, parentKeyID uuid.UUID, purpose KeyPurpose) (*KeyEntry, error)

		IsEmpty(ctx context.Context) (bool, error)
		CreateKey(ctx context.Context, key *EncryptionKey) (*EncryptionKey, error)
		GetKeyByID(ctx context.Context, keyID uuid.UUID, withEnvelopes bool) (*EncryptionKey, error)
	}
)
