package encryption

import (
	"context"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/util"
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
			ID:          uuid.New(),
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

	return nil
}

func (s *EncryptionService) GetKeyByID(ctx context.Context, keyID uuid.UUID) (*model.EncryptionKey, error) {
	key, err := s.keyManager.GetKeyByID(ctx, keyID, false)
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}

func (s *EncryptionService) GetKeyByExternalRef(ctx context.Context, externalRef string) (*model.KeyEntry, error) {
	key, err := s.keyManager.ResolveExternalKey(ctx, externalRef)
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}

func (s *EncryptionService) GetKeyTest(ctx context.Context) (*model.KeyEntry, error) {
	key, err := s.keyManager.ResolveExternalKey(ctx, "local:master:v1")
	if err != nil {
		return nil, fmt.Errorf("failed to get key: %w", err)
	}
	return key, nil
}

func (s *EncryptionService) Encrypt(ctx context.Context, keyID uuid.UUID, plaintext []byte, aad []byte) ([]byte, error) {
	key, err := s.keyManager.ResolveKeyEntry(ctx, keyID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve key: %w", err)
	}

	encrypted, err := util.EncryptWithRandNonce(key.Payload, plaintext, aad)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt data: %w", err)
	}

	return encrypted, nil
}

func (s *EncryptionService) EncryptByKey(ctx context.Context, key model.KeyEntry, plaintext []byte, aad []byte) ([]byte, error) {
	encrypted, err := util.EncryptWithRandNonce(key.Payload, plaintext, aad)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt data: %w", err)
	}

	return encrypted, nil
}

func (s *EncryptionService) Decrypt(ctx context.Context, keyID uuid.UUID, ciphertext []byte, aad []byte) ([]byte, error) {
	key, err := s.keyManager.ResolveKeyEntry(ctx, keyID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve key: %w", err)
	}

	decrypted, err := util.DecryptWithRandNonce(key.Payload, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt data: %w", err)
	}

	return decrypted, nil
}

func (s *EncryptionService) GetOrCreateIntermediateKey(ctx context.Context, parentKeyID uuid.UUID) (*model.KeyEntry, error) {
	return s.keyManager.GetOrCreateIntermediateKey(ctx, parentKeyID)
}

func (s *EncryptionService) GetSystemEncryptionKey(ctx context.Context) (*model.KeyEntry, error) {
	key, err := s.keyManager.ResolveExternalKey(ctx, s.cfg.MasterKeyRef)
	if err != nil {
		return nil, fmt.Errorf("failed to get system encryption key: %w", err)
	}
	intermediate, err := s.keyManager.GetOrCreateIntermediateKey(ctx, key.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get or create intermediate key: %w", err)
	}

	return intermediate, nil
}

func (s *EncryptionService) NewDek(ctx context.Context, parentKeyID uuid.UUID) (*model.KeyEntry, error) {
	return s.keyManager.NewKeyWithParent(ctx, parentKeyID, model.KeyPurposeDataEncryption)
}
