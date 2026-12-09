package conn

import (
	"context"
	"encoding/json"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/repository"
	"strconv"
	"uuid"

	"github.com/jackc/pgx/v5"
)

type (
	ConnService struct {
		connRepo    *repository.ConnectionRepo
		cfg         *config.Config
		keyProvider KeyProvider
	}

	KeyProvider interface {
		GetKeyTest(ctx context.Context) (*model.EncryptionKey, error)
	}
)

func NewConnService(cfg *config.Config, repo *repository.ConnectionRepo, provider KeyProvider) *ConnService {
	return &ConnService{
		cfg:         cfg,
		connRepo:    repo,
		keyProvider: provider,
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
	conn, err := s.connRepo.GetUserConnByProviderAndAccountID(ctx, userID, provider, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed get user conn by provider and accountID: %w", err)
	}
	return conn, nil
}

// tg

func (s *ConnService) GetSessionByConnID(ctx context.Context, connID uuid.UUID) (res []byte, err error) {
	creds, err := s.connRepo.GetCredsByConnID(ctx, connID)
	if err != nil {
		return nil, fmt.Errorf("failed to get creds: %w", err)
	}

	var tgCreds model.TelegramCredentials
	err = json.Unmarshal(creds.EncryptedPayload, &tgCreds)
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
	return s.connRepo.SaveCredsEncryptedPayload(ctx, connID, bytes)
}

func (s *ConnService) NewSession(ctx context.Context, userID uuid.UUID, accountID int64, data []byte) (uuid.UUID, error) {
	key, err := s.keyProvider.GetKeyTest(ctx)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to get key: %w", err)
	}
	bytes, err := json.Marshal(model.TelegramCredentials{
		Session: data,
	})
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to marshal session: %w", err)
	}
	// TODO: implement encryption
	connection := &model.Connection{
		UserID:            userID,
		Provider:          model.ConnectionProviderTelegram,
		ExternalAccountID: strconv.FormatInt(accountID, 10),
		DisplayName:       "tg conn",
		Metadata:          make(map[string]interface{}),
		Credentials: &model.Credentials{
			AuthType:         model.OAuthTypeSession,
			EncryptedPayload: bytes,
			KeyID:            key.ID,
		},
	}

	connection, err = s.connRepo.CreateConnectionWithCredentials(ctx, connection)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to create new session: %w", err)
	}

	return connection.ID, nil
}
