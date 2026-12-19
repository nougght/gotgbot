package conn

import (
	"context"
	"encoding/json"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/repository"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
)

type (
	ConnService struct {
		connRepo  *repository.ConnectionRepo
		cfg       *config.Config
		ecnryptor Encryptor
	}

	Encryptor interface {
		Encrypt(ctx context.Context, keyID uuid.UUID, plaintext []byte, aad []byte) ([]byte, error)
		EncryptByKey(ctx context.Context, key model.KeyEntry, plaintext []byte, aad []byte) ([]byte, error)
		Decrypt(ctx context.Context, keyID uuid.UUID, ciphertext []byte, aad []byte) ([]byte, error)
		GetSystemEncryptionKey(ctx context.Context) (*model.KeyEntry, error)
		NewDek(ctx context.Context, parentKeyID uuid.UUID) (*model.KeyEntry, error)
	}

	ConnCredsAAD struct {
		ConnectionID uuid.UUID
		KeyID        uuid.UUID
		AuthType     model.AuthType
		Provider     string
	}
)

var (
	_ model.AAD = (*ConnCredsAAD)(nil)
)

func (c *ConnCredsAAD) Encode() []byte {
	return []byte(fmt.Sprintf("%s:%s:%s:%s", c.ConnectionID.String(), c.KeyID.String(), c.AuthType, c.Provider))
}

func NewConnService(cfg *config.Config, repo *repository.ConnectionRepo, encryptor Encryptor) *ConnService {
	return &ConnService{
		cfg:       cfg,
		connRepo:  repo,
		ecnryptor: encryptor,
	}
}

func (s *ConnService) GetUserConnsByProvider(ctx context.Context, userID uuid.UUID, provider model.ConnectionProvider) (creds []*model.Connection, err error) {
	conns, err := s.connRepo.GetUserConnsByProvider(ctx, userID, provider)
	if err != nil {
		return nil, fmt.Errorf("failed get user conns by provider: %w", err)
	}
	return conns, nil
}

func (s *ConnService) GetUserConnByProviderAndAccountID(ctx context.Context, userID uuid.UUID, provider model.ConnectionProvider, accountID string) (creds *model.Connection, err error) {
	conn, err := s.connRepo.GetUserConnByProviderAndAccountID(ctx, userID, provider, accountID, true)
	if err != nil {
		return nil, fmt.Errorf("failed get user conn by provider and accountID: %w", err)
	}
	return conn, nil
}

func (s *ConnService) GetUserConnByMetadataKV(ctx context.Context, key string, value string) (*model.Connection, error) {
	return s.connRepo.GetUserConnByMetadataKV(ctx, key, value)
}

// tg

func (s *ConnService) GetSessionByConnID(ctx context.Context, connID uuid.UUID) (res []byte, err error) {
	creds, err := s.connRepo.GetCredsByConnID(ctx, connID)
	if err != nil {
		return nil, fmt.Errorf("failed to get creds: %w", err)
	}

	decryptedPayload, err := s.ecnryptor.Decrypt(ctx, creds.KeyID, creds.EncryptedPayload, (&ConnCredsAAD{
		ConnectionID: connID,
		KeyID:        creds.KeyID,
		AuthType:     creds.AuthType,
		Provider:     string(model.ConnectionProviderTelegram),
	}).Encode())
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt session data: %w", err)
	}

	var tgCreds model.TelegramCredentials
	err = json.Unmarshal(decryptedPayload, &tgCreds)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal session data: %w", err)
	}
	if len(tgCreds.Session) == 0 {
		return nil, pgx.ErrNoRows
	}
	return tgCreds.Session, nil
}

func (s *ConnService) StoreSession(ctx context.Context, connID uuid.UUID, data []byte) error {
	bytes, err := json.Marshal(model.TelegramCredentials{
		Session: data,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal session: %w", err)
	}

	key, err := s.getConnEncryptionKey(ctx)
	if err != nil {
		return err
	}

	// TODO: add DEK
	encrypted, err := s.ecnryptor.EncryptByKey(ctx, *key, bytes, (&ConnCredsAAD{
		ConnectionID: connID,
		KeyID:        key.ID,
		AuthType:     model.AuthTypeSession,
		Provider:     string(model.ConnectionProviderTelegram),
	}).Encode())
	if err != nil {
		return fmt.Errorf("failed to encrypt session: %w", err)
	}

	return s.connRepo.SaveCredsKeyAndPayload(ctx, connID, key.ID, encrypted)
}

func (s *ConnService) NewSession(ctx context.Context, userID uuid.UUID, accountID int64, data []byte) (uuid.UUID, error) {
	bytes, err := json.Marshal(model.TelegramCredentials{
		Session: data,
	})
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to marshal session: %w", err)
	}

	connection := &model.Connection{
		ID:                uuid.New(),
		UserID:            userID,
		Provider:          model.ConnectionProviderTelegram,
		ExternalAccountID: strconv.FormatInt(accountID, 10),
		DisplayName:       "tg conn",
		Metadata:          make(map[string]interface{}),
		Credentials: &model.Credentials{
			AuthType: model.AuthTypeSession,
		},
	}

	key, err := s.getConnEncryptionKey(ctx)
	if err != nil {
		return uuid.Nil(), err
	}

	encrypted, err := s.ecnryptor.EncryptByKey(ctx, *key, bytes, (&ConnCredsAAD{
		ConnectionID: connection.ID,
		KeyID:        key.ID,
		AuthType:     connection.Credentials.AuthType,
		Provider:     string(connection.Provider),
	}).Encode())
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to encrypt session: %w", err)
	}

	connection.Credentials.KeyID = key.ID
	connection.Credentials.EncryptedPayload = encrypted

	connection, err = s.connRepo.CreateConnectionWithCredentials(ctx, connection)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to create new session: %w", err)
	}

	return connection.ID, nil
}

func (s *ConnService) NewGMConnection(ctx context.Context, data *model.NewOAuthConn) (uuid.UUID, error) {
	bytes, err := json.Marshal(model.OAuthCredentials{
		RefreshToken: data.RefreshToken,
		ExpiresAt:    data.ExpiresAt,
		TokenType:    "Bearer",
		Scopes:       data.Scopes,
	})
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to marshal session: %w", err)
	}

	connection := &model.Connection{
		ID:                uuid.New(),
		UserID:            data.UserID,
		Provider:          model.ConnectionProviderGoogle,
		ExternalAccountID: data.AccountID,
		DisplayName:       "google conn",
		Metadata:          data.Parameters,
		Credentials: &model.Credentials{
			AuthType: model.AuthTypeOAuth2,
		},
	}

	key, err := s.GetNewDek(ctx)
	if err != nil {
		return uuid.Nil(), err
	}

	encrypted, err := s.ecnryptor.EncryptByKey(ctx, *key, bytes, (&ConnCredsAAD{
		ConnectionID: connection.ID,
		KeyID:        key.ID,
		AuthType:     connection.Credentials.AuthType,
		Provider:     string(connection.Provider),
	}).Encode())
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to encrypt session: %w", err)
	}

	connection.Credentials.KeyID = key.ID
	connection.Credentials.EncryptedPayload = encrypted

	connection, err = s.connRepo.CreateConnectionWithCredentials(ctx, connection)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to create new session: %w", err)
	}

	return connection.ID, nil
}

func (s *ConnService) UpdateGMCreds(ctx context.Context, connID uuid.UUID, refreshToken []byte, expiresAt time.Time, scopes []string) error {
	creds, err := s.connRepo.GetCredsByConnID(ctx, connID)
	if err != nil {
		return fmt.Errorf("failed to get creds: %w", err)
	}

	bytes, err := json.Marshal(model.OAuthCredentials{
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
		TokenType:    "Bearer",
		Scopes:       scopes,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal oauth creds: %w", err)
	}

	encrypted, err := s.ecnryptor.Encrypt(ctx, creds.KeyID, bytes, (&ConnCredsAAD{
		ConnectionID: connID,
		KeyID:        creds.KeyID,
		AuthType:     model.AuthTypeOAuth2,
		Provider:     string(model.ConnectionProviderGoogle),
	}).Encode())
	if err != nil {
		return fmt.Errorf("failed to encrypt oauth creds wiht keyID '%s': %w", creds.KeyID.String(), err)
	}

	return s.connRepo.SaveCredsKeyAndPayload(ctx, connID, creds.KeyID, encrypted)
}

func (s *ConnService) GetUserOauthCredsByProviderAndAccountID(ctx context.Context, userID uuid.UUID, provider model.ConnectionProvider, accountID string) (res *model.OAuthCredentials, err error) {
	conn, err := s.GetUserConnByProviderAndAccountID(ctx, userID, provider, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed get user conn by provider and accountID: %w", err)
	}
	if conn.Credentials == nil {
		return nil, fmt.Errorf("no credentials found for connection with ID '%s'", conn.ID.String())
	}
	creds := conn.Credentials

	decryptedPayload, err := s.ecnryptor.Decrypt(ctx, creds.KeyID, creds.EncryptedPayload, (&ConnCredsAAD{
		ConnectionID: conn.ID,
		KeyID:        creds.KeyID,
		AuthType:     creds.AuthType,
		Provider:     string(conn.Provider),
	}).Encode())
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt session data: %w", err)
	}

	var oauthCreds model.OAuthCredentials
	err = json.Unmarshal(decryptedPayload, &oauthCreds)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal session data: %w", err)
	}

	return &oauthCreds, nil
}

func (s *ConnService) getConnEncryptionKey(ctx context.Context) (*model.KeyEntry, error) {
	key, err := s.ecnryptor.GetSystemEncryptionKey(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection encryption key: %w", err)
	}
	return key, nil
}

func (s *ConnService) GetNewDek(ctx context.Context) (*model.KeyEntry, error) {
	parentKey, err := s.getConnEncryptionKey(ctx)
	if err != nil {
		return nil, err
	}
	return s.ecnryptor.NewDek(ctx, parentKey.ID)
}
