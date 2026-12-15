package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	database "gotgbot/repository/db"
	"uuid"

	"github.com/jackc/pgx/v5"
)

type KeysRepo struct {
	db  database.DB
	cfg *config.Config
}

func NewKeysRepo(db database.DB, cfg *config.Config) *KeysRepo {
	return &KeysRepo{
		db:  db,
		cfg: cfg,
	}
}

func (r *KeysRepo) Create(ctx context.Context, key *model.EncryptionKey) (*model.EncryptionKey, error) {
	if err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		txRepo := *r
		txRepo.db = tx
		return txRepo.insertKey(ctx, key)
	}); err != nil {
		return nil, err
	}
	return key, nil
}

func (r *KeysRepo) insertKey(ctx context.Context, key *model.EncryptionKey) error {
	query := `
		INSERT INTO encryption_keys(
			 id, purpose, external_ref, algorithm, status, version                   
		)
		VALUES($1, $2, $3, $4, $5, $6)
		RETURNING encryption_count, encryption_limit;`

	err := r.db.QueryRow(ctx, query, key.ID, key.Purpose, key.ExternalRef, key.Algorithm, key.Status, key.Version).
		Scan(&key.EncryptionCount, &key.EncryptionLimit)
	if err != nil {
		return fmt.Errorf("insert failed: %w", err)
	}

	for _, envelope := range key.Envelopes {
		if _, err := r.AddEnvelope(ctx, envelope); err != nil {
			return err
		}
	}

	return nil
}

func (r *KeysRepo) GetByID(ctx context.Context, id uuid.UUID, withEnvelopes bool) (*model.EncryptionKey, error) {
	db := r.db
	query := `
		SELECT * FROM encryption_keys WHERE id = $1;`

	rows, err := db.Query(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	key, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[model.EncryptionKey])
	if err != nil {
		return nil, err
	}

	if !withEnvelopes {
		return key, nil
	}

	key.Envelopes, err = r.getEnvelopes(ctx, id, nil)
	if err != nil {
		return nil, err
	}

	return key, nil
}

// LoadEnvelopesByTypes loads envelopes with any of types provided,
// if types is nil, loads all types
func (r *KeysRepo) LoadEnvelopesByTypes(ctx context.Context, key *model.EncryptionKey, types []model.EnvelopeType) (*model.EncryptionKey, error) {
	envelopes, err := r.getEnvelopes(ctx, key.ID, types)
	if errors.Is(err, sql.ErrNoRows) {
		return key, nil
	}
	if err != nil {
		return nil, err
	}

	key.Envelopes = envelopes
	return key, nil
}

func (r *KeysRepo) getEnvelopes(ctx context.Context, keyId uuid.UUID, types []model.EnvelopeType) ([]*model.KeyEnvelope, error) {
	db := r.db

	queryEnvolopes := `
		SELECT * FROM key_envelopes 
		WHERE key_id = $1
			AND ($2::text[] IS NULL OR type = ANY($2));`
	rows, err := db.Query(ctx, queryEnvolopes, keyId, types)
	if err != nil {
		return nil, fmt.Errorf("query envelopes failed: %w", err)
	}
	defer rows.Close()

	envelopes, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByName[model.KeyEnvelope])
	if err != nil {
		return nil, fmt.Errorf("collect envelopes failed: %w", err)
	}

	return envelopes, nil
}

func (r *KeysRepo) GetExternal(ctx context.Context, externalRef string) (*model.EncryptionKey, error) {
	db := r.db
	query := `
		SELECT * FROM encryption_keys WHERE external_ref = $1;`

	rows, err := db.Query(ctx, query, externalRef)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	key, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[model.EncryptionKey])
	if err != nil {
		return nil, fmt.Errorf("collect key failed: %w", err)
	}

	return key, nil
}

func (r *KeysRepo) IsEmpty(ctx context.Context) (bool, error) {
	db := r.db
	query := `
		SELECT EXISTS(SELECT 1 FROM encryption_keys);`

	var exists bool
	err := db.QueryRow(ctx, query).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("query failed: %w", err)
	}

	return !exists, nil
}

func (r *KeysRepo) AddEnvelope(ctx context.Context, envelope *model.KeyEnvelope) (*model.KeyEnvelope, error) {
	db := r.db
	query := `
		INSERT INTO key_envelopes(
			 key_id, protector_key_id, type, format_version, encrypted_payload, parameters
		)
		VALUES($1, $2, $3, $4, $5, $6)
		RETURNING id;`

	err := db.QueryRow(ctx, query, envelope.KeyID, envelope.ProtectorKeyID, envelope.Type, envelope.FormatVersion, envelope.EncryptedPayload, envelope.Parameters).
		Scan(&envelope.ID)
	if err != nil {
		return nil, fmt.Errorf("insert envelope failed: %w", err)
	}

	return envelope, nil
}

func (r *KeysRepo) ReserveUsage(ctx context.Context, id uuid.UUID, count uint64) error {
	db := r.db
	query := `
		UPDATE encryption_keys
		SET encryption_count = encryption_count + $1
		WHERE id = $2 AND (encryption_count + $1) <= encryption_limit;`

	tag, err := db.Exec(ctx, query, count, id)
	if err != nil {
		return fmt.Errorf("reserve usage failed: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("not enough encryption capacity")
	}

	return nil
}

func (r *KeysRepo) GetActiveIntermediateKey(ctx context.Context, parentID uuid.UUID) (*model.EncryptionKey, error) {
	db := r.db
	query := `
		SELECT k.* FROM encryption_keys k
		         JOIN key_envelopes ke ON ke.key_id = k.id
		         WHERE k.status = $1
				AND ke.protector_key_id = $2
				AND k.encryption_count < k.encryption_limit;`

	key, err := db.Query(ctx, query, model.KeyStatusActive, parentID)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer key.Close()

	res, err := pgx.CollectOneRow(key, pgx.RowToAddrOfStructByName[model.EncryptionKey])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("collect failed: %w", err)
	}

	return res, nil
}

func (r *KeysRepo) DeleteKeyAndEnvelopes(ctx context.Context, id uuid.UUID) error {
	db := r.db
	query := `DELETE FROM key_envelopes WHERE key_id = $1;`
	_, err := db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete envelopes failed: %w", err)
	}

	query = `DELETE FROM encryption_keys WHERE id = $1;`
	_, err = db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete envelopes failed: %w", err)
	}

	return nil
}
