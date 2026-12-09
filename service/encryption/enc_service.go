package encryption

import (
	"context"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/repository"
	"uuid"
)

type EncryptionService struct {
	KeysRepo *repository.KeysRepo
	cfg      *config.Config
}

func NewEncryptionService(cfg *config.Config, keysRepo *repository.KeysRepo) *EncryptionService {
	return &EncryptionService{
		cfg:      cfg,
		KeysRepo: keysRepo,
	}
}

func (s *EncryptionService) Start(ctx context.Context) error {
	empty, err := s.KeysRepo.IsEmpty(ctx)
	if err != nil {
		return fmt.Errorf("failed to check if keys repo is empty: %w", err)
	}

	if empty {

		_, err = s.KeysRepo.Create(ctx, &model.EncryptionKey{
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
	key, err := s.KeysRepo.GetByID(ctx, keyID)
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}

func (s *EncryptionService) GetKeyByExternalRef(ctx context.Context, externalRef string) (*model.EncryptionKey, error) {
	key, err := s.KeysRepo.GetExternal(ctx, externalRef)
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}

func (s *EncryptionService) GetKeyTest(ctx context.Context) (*model.EncryptionKey, error) {
	key, err := s.KeysRepo.GetExternal(ctx, "local:master:v1")
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}
