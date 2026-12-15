//go:build int

package encryption

import (
	"context"
	"errors"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/repository"
	database "gotgbot/repository/db"
	"gotgbot/util"
	"log"
	"os"
	"testing"
	"uuid"

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

var (
	cfg              *config.Config
	repo             *repository.KeysRepo
	externalResolver ExternalResolverFunc
)

const (
	testExternalRef = "local:test"
	testKeyStr      = "6GM2a9rU8UkTysEEImyUwAJA7/Wz2OAXPtXv17Yfv/Q="
)

func TestMain(m *testing.M) {
	var err error
	pcfg, err := env.ParseAs[database.PostgresConfig]()
	if err != nil {
		log.Fatal(err)
	}
	cfg = &config.Config{
		Postgres: pcfg,
	}

	db, err := database.Connect(context.Background(), &cfg.Postgres)
	if err != nil {
		log.Fatalf("db connect failed: %s", err.Error())
	}
	defer db.Close()
	repo = repository.NewKeysRepo(db, cfg)
	externalResolver = func(ctx context.Context, externalRef string) ([]byte, error) {
		if externalRef == testExternalRef {
			raw, err := util.DecodeBytesStr(testKeyStr)
			if err != nil {
				return nil, err
			}
			return raw, nil
		}
		return nil, fmt.Errorf("unknown external key ref: %s", externalRef)
	}

	_, err = repo.GetExternal(context.Background(), testExternalRef)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = repo.Create(context.Background(), &model.EncryptionKey{
			ID:          uuid.New(),
			Purpose:     model.KeyPurposeKeyEncryption,
			Algorithm:   model.KeyAlgorithmAES256GCM,
			Status:      model.KeyStatusActive,
			Version:     1,
			ExternalRef: new(testExternalRef),
		})
	}
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(m.Run())
}

func TestInt_ResolveNewKey(t *testing.T) {
	m := NewKeyManager(cfg, repo, externalResolver)
	ctx := context.Background()

	m.cache.DeleteAll()
	parentKey, err := m.ResolveExternalKey(ctx, testExternalRef)
	require.NoError(t, err)

	newKey, err := m.NewKeyWithParent(ctx, parentKey.ID, model.KeyPurposeKeyEncryption)
	require.NoError(t, err)

	plaintext := "Test Data 123"
	aad := "test:123"

	encrypted, err := util.EncryptWithRandNonce(newKey.Payload, []byte(plaintext), []byte(aad))
	require.NoError(t, err)

	m.cache.DeleteAll()

	key, err := m.ResolveKeyEntry(ctx, newKey.ID)
	require.NoError(t, err)

	require.Equal(t, newKey.Payload, key.Payload)

	decrypted, err := util.DecryptWithRandNonce(key.Payload, encrypted, []byte(aad))
	require.NoError(t, err)

	require.Equal(t, plaintext, string(decrypted))
}

func TestInt_IntermediateKey(t *testing.T) {
	m := NewKeyManager(cfg, repo, externalResolver)
	ctx := context.Background()

	m.cache.DeleteAll()
	parentKey, err := m.ResolveExternalKey(ctx, testExternalRef)
	require.NoError(t, err)

	newKey, err := m.NewKeyWithParent(ctx, parentKey.ID, model.KeyPurposeKeyEncryption)
	require.NoError(t, err)

	intermediate, err := m.GetOrCreateIntermediateKey(ctx, newKey.ID)
	require.NoError(t, err)

	plaintext := "Test Data 123"
	aad := "test:123"

	encrypted, err := util.EncryptWithRandNonce(intermediate.Payload, []byte(plaintext), []byte(aad))
	require.NoError(t, err)

	m.cache.DeleteAll()

	key, err := m.ResolveKeyEntry(ctx, intermediate.ID)
	require.NoError(t, err)

	require.Equal(t, intermediate.Payload, key.Payload)

	decrypted, err := util.DecryptWithRandNonce(key.Payload, encrypted, []byte(aad))
	require.NoError(t, err)

	require.Equal(t, plaintext, string(decrypted))
}

func TestInt_IntermediateKeyAndDek(t *testing.T) {
	m := NewKeyManager(cfg, repo, externalResolver)
	ctx := context.Background()

	m.cache.DeleteAll()
	parentKey, err := m.ResolveExternalKey(ctx, testExternalRef)
	require.NoError(t, err)

	newKey, err := m.NewKeyWithParent(ctx, parentKey.ID, model.KeyPurposeKeyEncryption)
	require.NoError(t, err)

	intermediate, err := m.GetOrCreateIntermediateKey(ctx, newKey.ID)
	require.NoError(t, err)

	dek, err := m.NewKeyWithParent(ctx, intermediate.ID, model.KeyPurposeDataEncryption)
	require.NoError(t, err)

	plaintext := "Test Data 123"
	aad := "test:123"

	encrypted, err := util.EncryptWithRandNonce(dek.Payload, []byte(plaintext), []byte(aad))
	require.NoError(t, err)

	m.cache.DeleteAll()

	key, err := m.ResolveKeyEntry(ctx, dek.ID)
	require.NoError(t, err)

	require.Equal(t, dek.Payload, key.Payload)

	decrypted, err := util.DecryptWithRandNonce(key.Payload, encrypted, []byte(aad))
	require.NoError(t, err)

	require.Equal(t, plaintext, string(decrypted))
}
