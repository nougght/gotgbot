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
)
