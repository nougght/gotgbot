package repository

import (
	"context"
	"errors"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	database "gotgbot/repository/db"
	"log"
	"uuid"

	"github.com/gotd/td/session"
	"github.com/jackc/pgx/v5"
)

type ConnectionRepo struct {
	db  database.DB
	cfg *config.Config
}

func NewConnectionRepo(db database.DB, cfg *config.Config) *ConnectionRepo {
	return &ConnectionRepo{
		db:  db,
		cfg: cfg,
	}
}

func (s *ConnectionRepo) GetUserConnsByProvider(
	ctx context.Context,
	userID uuid.UUID,
	provider model.ConnectionProvider,
) (creds []*model.Connection, err error) {
	query := `
		SELECT * FROM connections
		WHERE user_id = $1 AND provider = $2;`

	rows, err := s.db.Query(ctx, query, userID, provider)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	res, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByName[model.Connection])
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("not found session")
		return nil, session.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("collect failed: %w", err)
	}

	return res, err
}

func (s *ConnectionRepo) GetUserConnByProviderAndAccountID(ctx context.Context, userID uuid.UUID, provider model.ConnectionProvider, accountID string, withCreds bool) (conn *model.Connection, err error) {
	query := `
		SELECT * FROM connections
		WHERE user_id = $1 AND provider = $2 AND external_account_id = $3;`

	rows, err := s.db.Query(ctx, query, userID, provider, accountID)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	res, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[model.Connection])
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("not found session")
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("collect failed: %w", err)
	}

	if withCreds {
		creds, err := s.GetCredsByConnID(ctx, res.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to get creds: %w", err)
		}
		res.Credentials = creds
	}

	return res, err
}

func (s *ConnectionRepo) GetUserConnByMetadataKV(ctx context.Context, key string, value string) (*model.Connection, error) {
	query := `
		SELECT * FROM connections c
		WHERE c.metadata->>$1 = $2`

	rows, err := s.db.Query(ctx, query, key, value)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	res, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[model.Connection])
	if err != nil {
		return nil, fmt.Errorf("collect failed: %w", err)
	}

	return res, err
}

func (s *ConnectionRepo) GetCredsByConnID(ctx context.Context, connID uuid.UUID) (creds *model.Credentials, err error) {
	query := `
		SELECT * FROM connection_credentials
		WHERE connection_id = $1;`

	rows, err := s.db.Query(ctx, query, connID)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	res, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[model.Credentials])
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("not found session")
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("collect failed: %w", err)
	}

	return res, err
}

func (s *ConnectionRepo) SaveCredsKeyAndPayload(ctx context.Context, connectionID uuid.UUID, keyID uuid.UUID, payload []byte) error {
	// TODO: add lock for update
	query := `
		UPDATE connection_credentials
		SET encrypted_payload = $1,
		    key_id = $2,
		    version = version + 1
		WHERE connection_id = $3;`

	_, err := s.db.Exec(ctx, query, payload, keyID, connectionID)
	if err != nil {
		return fmt.Errorf("failed to update creds: %w", err)
	}

	return nil
}

func (s *ConnectionRepo) CreateConnectionWithCredentials(ctx context.Context, conn *model.Connection) (*model.Connection, error) {
	query := `
		INSERT INTO connections (
			 id,
			 user_id,
			 provider,
			 external_account_id,
			 display_name,
			 metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id;
	`
	err := s.db.QueryRow(ctx, query,
		conn.ID,
		conn.UserID,
		conn.Provider,
		conn.ExternalAccountID,
		conn.DisplayName,
		conn.Metadata,
	).Scan(&conn.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection: %w", err)
	}

	if conn.Credentials == nil {
		return conn, nil
	}

	conn.Credentials.ConnectionID = conn.ID
	_, err = s.CreateConnectionCredentials(ctx, conn.Credentials)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection credentials: %w", err)
	}

	return conn, nil
}

func (s *ConnectionRepo) CreateConnectionCredentials(ctx context.Context, creds *model.Credentials) (*model.Credentials, error) {
	query := `
		INSERT INTO connection_credentials (
			 connection_id,
			 key_id,
			 auth_type,
			 encrypted_payload
		)
		VALUES ($1, $2, $3, $4)
	`

	_, err := s.db.Exec(ctx, query, creds.ConnectionID, creds.KeyID, creds.AuthType, creds.EncryptedPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection credentials: %w", err)
	}

	return creds, nil
}

//
//func (r *ConnectionRepo) AddCreds(ctx context.Context, data []byte) error {
//	query := `
//		INSERT INTO sessions
//		(	user_id,
//			account_id,
//			email,
//			source,
//		 	active,
//		 	refresh_token_hash,
//		 	scopes,
//		 	expires_at
//		)
//		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
//		`
//
//	_, err := r.db.Exec(ctx, query)
//
//	return err
//}
