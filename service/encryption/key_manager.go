package encryption

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/repository"
	"gotgbot/util"
	"text/template"
	"uuid"

	"github.com/ammario/keymutex"
	"github.com/jackc/pgx/v5"
	ttlcache "github.com/jellydator/ttlcache/v3"
)

type (
	KeyManager struct {
		repo *repository.KeysRepo
		// cache with fixed ttl
		cache *ttlcache.Cache[uuid.UUID, *model.KeyEntry]
		// mutex for separate block operations
		mu keymutex.Map[uuid.UUID]

		extFunc ExternalResolverFunc
	}
	ExternalResolverFunc func(ctx context.Context, externalRef string) ([]byte, error)
)

var (
	ErrKeyNotFound = errors.New("err_key_not_found")

	templateKeyAAD = template.Must(template.New("keyAADTemplate").Parse(keyAADTemplate))
)

const (
	keyAADTemplate = "{{.id}}:{{.purpose}}:{{.parentKeyID}}"
)

func NewKeyManager(cfg *config.Config, repo *repository.KeysRepo, externalResolver ExternalResolverFunc) *KeyManager {
	cache := ttlcache.New[uuid.UUID, *model.KeyEntry](
		// fixed ttl, without extension on read
		ttlcache.WithDisableTouchOnHit[uuid.UUID, *model.KeyEntry](),
		// TODO: add key ttl to config
		ttlcache.WithTTL[uuid.UUID, *model.KeyEntry](model.DefaultKeyCacheTTL),
	)
	return &KeyManager{
		repo:    repo,
		cache:   cache,
		extFunc: externalResolver,
	}
}

// ResolveKeyEntry returns model.KeyEntry with decrypted payload,
// with ErrKeyNotFound if resolve failed
func (m *KeyManager) ResolveKeyEntry(ctx context.Context, keyID uuid.UUID) (res *model.KeyEntry, err error) {
	m.mu.Lock(keyID)
	defer m.mu.Unlock(keyID)

	cached := m.cache.Get(keyID)
	if cached != nil {
		return cached.Value(), nil
	}

	key, err := m.getKey(ctx, keyID)
	if err != nil {
		return nil, err
	}
	//TODO: add status check

	res = &model.KeyEntry{
		ID:        key.ID,
		Purpose:   key.Purpose,
		Algorithm: key.Algorithm,
		Status:    key.Status,
	}

	// load external key
	if key.ExternalRef != nil {
		payload, err := m.extFunc(ctx, *key.ExternalRef)
		if err != nil {
			return nil, fmt.Errorf("failed resolve external key: %w", err)
		}

		res.Payload = payload
		return res, nil
	}

	key, err = m.repo.LoadEnvelopesByTypes(ctx, key, []model.EnvelopeType{model.EnvelopeSymmetric})
	if err != nil {
		return nil, err
	}
	if len(key.Envelopes) == 0 {
		return nil, fmt.Errorf("resolve failed, empty symmetric envelopes")
	}

	envelope := key.Envelopes[0]
	if envelope.ProtectorKeyID == nil {
		return nil, fmt.Errorf("resolve failed, empty protector key")
	}
	parentKeyID := *envelope.ProtectorKeyID
	parentKey, err := m.ResolveKeyEntry(ctx, parentKeyID)
	if err != nil {
		return nil, fmt.Errorf("failed resolve parent key: %w", err)
	}

	aad, err := buildKeyAAD(key, parentKeyID)
	if err != nil {
		return nil, fmt.Errorf("failed build AAD: %w", err)
	}

	decryptedPayload, err := m.UnwrapKey(ctx, parentKey, envelope.EncryptedPayload, aad)
	if err != nil {
		return nil, fmt.Errorf("failed unwrap key: %w", err)
	}

	res.Payload = decryptedPayload

	// store new key entry in cache
	m.cache.Set(keyID, res, ttlcache.DefaultTTL)

	return res, nil
}

func (m *KeyManager) UnwrapKey(ctx context.Context, parentKey *model.KeyEntry, encryptedPayload []byte, aad []byte) ([]byte, error) {
	if parentKey.Purpose != model.KeyPurposeKeyEncryption {
		return nil, fmt.Errorf("unexpected parent key purpose: want '%s', got '%s'", model.KeyPurposeKeyEncryption, parentKey.Purpose)
	}
	if parentKey.Algorithm != model.KeyAlgorithmAES256GCM {
		return nil, fmt.Errorf("unexpected parent key algorithm '%s'", parentKey.Algorithm)
	}

	decryptedKey, err := util.DecryptWithRandNonce(parentKey.Payload, encryptedPayload, aad)
	if err != nil {
		return nil, err
	}

	return decryptedKey, nil
}

func (m *KeyManager) WrapKey(ctx context.Context, parentKey *model.KeyEntry, payload []byte, aad []byte) ([]byte, error) {
	if parentKey.Purpose != model.KeyPurposeKeyEncryption {
		return nil, fmt.Errorf("unexpected parent key purpose: want '%s', got '%s'", model.KeyPurposeKeyEncryption, parentKey.Purpose)
	}
	if parentKey.Algorithm != model.KeyAlgorithmAES256GCM {
		return nil, fmt.Errorf("unexpected parent key algorithm '%s'", parentKey.Algorithm)
	}

	encryptedKey, err := util.EncryptWithRandNonce(parentKey.Payload, payload, aad)
	if err != nil {
		return nil, err
	}

	return encryptedKey, nil
}

func (m *KeyManager) NewKeyWithParent(ctx context.Context, parentKeyID uuid.UUID, purpose model.KeyPurpose) (*model.KeyEntry, error) {
	parentKey, err := m.ResolveKeyEntry(ctx, parentKeyID)
	if err != nil {
		return nil, fmt.Errorf("failed resolve parent key: %w", err)
	}

	newKeyPayload := util.Gen32()
	key := &model.EncryptionKey{
		ID:      uuid.New(),
		Purpose: purpose,
	}
	aad, err := buildKeyAAD(&model.EncryptionKey{ID: uuid.New(), Purpose: model.KeyPurposeKeyEncryption}, parentKeyID)
	if err != nil {
		return nil, fmt.Errorf("failed build AAD: %w", err)
	}

	key, err = m.repo.Create(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed create key: %w", err)
	}

	encryptedPayload, err := m.WrapKey(ctx, parentKey, newKeyPayload, aad)
	if err != nil {
		return nil, fmt.Errorf("failed wrap key: %w", err)
	}

	envelope, err := m.repo.AddEnvelope(ctx,
		&model.KeyEnvelope{
			KeyID:            key.ID,
			ProtectorKeyID:   &parentKeyID,
			Type:             model.EnvelopeSymmetric,
			FormatVersion:    1,
			EncryptedPayload: encryptedPayload,
		},
	)

	key.Envelopes = append(key.Envelopes, envelope)

	keyEntry := &model.KeyEntry{
		ID:        key.ID,
		Payload:   newKeyPayload,
		Algorithm: key.Algorithm,
		Purpose:   key.Purpose,
		Status:    key.Status,
	}

	m.cache.Set(key.ID, keyEntry, ttlcache.DefaultTTL)

	return keyEntry, nil
}

func (m *KeyManager) GetOrCreateIntermediateKey(ctx context.Context, parentKeyID uuid.UUID) (*model.KeyEntry, error) {
	key, err := m.repo.GetActiveIntermediateKey(ctx, parentKeyID)
	if errors.Is(err, sql.ErrNoRows) {
		keyEntry, err := m.NewKeyWithParent(ctx, parentKeyID, model.KeyPurposeKeyEncryption)
		if err != nil {
			return nil, fmt.Errorf("failed create intermediate key: %w", err)
		}
		return keyEntry, nil
	}

	return m.ResolveKeyEntry(ctx, key.ID)
}

// load key without envelopes
func (m *KeyManager) getKey(ctx context.Context, keyID uuid.UUID) (*model.EncryptionKey, error) {
	key, err := m.repo.GetByID(ctx, keyID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("not found key with ID '%s': %w", keyID.String(), ErrKeyNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get Key")
	}

	return key, nil
}

func (m *KeyManager) CreateKey(ctx context.Context, key *model.EncryptionKey) (*model.EncryptionKey, error) {
	return m.repo.Create(ctx, key)
}

func (m *KeyManager) GetKeyByID(ctx context.Context, id uuid.UUID, withEnvelopes bool) (*model.EncryptionKey, error) {
	return m.repo.GetByID(ctx, id, withEnvelopes)
}

// LoadEnvelopesByTypes loads envelopes with any of types provided,
// if types is nil, loads all types
func (m *KeyManager) LoadEnvelopesByTypes(ctx context.Context, key *model.EncryptionKey, types []model.EnvelopeType) (*model.EncryptionKey, error) {
	return m.repo.LoadEnvelopesByTypes(ctx, key, types)
}

func (m *KeyManager) GetKeyByExternalRef(ctx context.Context, externalRef string) (*model.EncryptionKey, error) {
	return m.repo.GetExternal(ctx, externalRef)
}

func (m *KeyManager) IsEmpty(ctx context.Context) (bool, error) {
	return m.repo.IsEmpty(ctx)
}

func buildKeyAAD(key *model.EncryptionKey, parentID uuid.UUID) ([]byte, error) {
	values := make(map[string]interface{})

	values["id"] = key.ID.String()
	values["purpose"] = key.Purpose
	values["parentKeyID"] = parentID.String()

	buf := bytes.NewBuffer(nil)
	err := templateKeyAAD.Execute(buf, values)
	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
