package encryption

import (
	"context"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"uuid"
)

type (
	EncryptionService struct {
		keyManager model.KeyManager
		cfg        *config.Config
	}
)

func NewEncryptionService(cfg *config.Config, keyManager model.KeyManager) *EncryptionService {
	return &EncryptionService{
		cfg:        cfg,
		keyManager: keyManager,
	}
}

func (s *EncryptionService) Start(ctx context.Context) error {
	empty, err := s.keyManager.IsEmpty(ctx)
	if err != nil {
		return fmt.Errorf("failed to check if keys repo is empty: %w", err)
	}

	if empty {

		_, err = s.keyManager.CreateKey(ctx, &model.EncryptionKey{
			Purpose:     model.KeyPurposeKeyEncryption,
			Algorithm:   model.KeyAlgorithmAES256GCM,
			Status:      model.KeyStatusActive,
			Version:     1,
			ExternalRef: new("local:master:v1"),
		})
		if err != nil {
			return fmt.Errorf("failed to create basic key: %w", err)
		}
	}
	_, err = s.GetKeyTest(ctx)
	if err != nil {
		return fmt.Errorf("failed to get key: %w", err)
	}
	return nil
}

func (s *EncryptionService) GetKeyByID(ctx context.Context, keyID uuid.UUID) (*model.EncryptionKey, error) {
	key, err := s.keyManager.GetKeyByID(ctx, keyID, false)
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}

func (s *EncryptionService) GetKeyByExternalRef(ctx context.Context, externalRef string) (*model.EncryptionKey, error) {
	key, err := s.keyManager.GetKeyByExternalRef(ctx, externalRef)
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}

func (s *EncryptionService) GetKeyTest(ctx context.Context) (*model.EncryptionKey, error) {
	key, err := s.keyManager.GetKeyByExternalRef(ctx, "local:master:v1")
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}
