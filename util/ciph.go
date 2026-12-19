package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
)

type (
	KeySimple interface {
		Parent() KeySimple
		Value() []byte
		AAD() []byte
	}
	KeySimpleImpl struct {
		parent KeySimple
		value  []byte
		aad    []byte
	}
)

func (k KeySimpleImpl) Parent() KeySimple {
	return k.parent
}
func (k KeySimpleImpl) Value() []byte {
	return k.value
}
func (k KeySimpleImpl) AAD() []byte {
	return k.aad
}

func Gen32() []byte {
	return GenBytes(32)
}

func GenBytes(size int) []byte {
	key := make([]byte, size)
	_, _ = rand.Read(key)
	return key
}

func EncodeBytesStr(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}
func DecodeBytesStr(data string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(data)
}

func EncryptWithRandNonce(key, data, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}

	return aead.Seal(nil, nil, data, aad), nil
}

func DecryptWithRandNonce(key, data, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}

	return aead.Open(nil, nil, data, aad)
}

// DecryptChain decrypts keys chain and returns decrypted key value
func DecryptKeyChain(key KeySimple) ([]byte, error) {
	if key.Parent() == nil {
		return key.Value(), nil
	}

	parentKey, err := DecryptKeyChain(key.Parent())
	if err != nil {
		return nil, err
	}

	decrypted, err := DecryptWithRandNonce(parentKey, key.Value(), key.AAD())
	if err != nil {
		return nil, err
	}

	return decrypted, nil
}

func EncryptDataWithNewKey(prev KeySimple, keyAad []byte, data []byte, aad []byte) ([]byte, KeySimple, error) {
	parentKey, err := DecryptKeyChain(prev)
	if err != nil {
		return nil, nil, err
	}

	keyRaw := Gen32()
	encryptedData, err := EncryptWithRandNonce(keyRaw, data, aad)
	if err != nil {
		return nil, nil, err
	}

	encryptedKey, err := EncryptWithRandNonce(parentKey, keyRaw, keyAad)
	if err != nil {
		return nil, nil, err
	}

	return encryptedData, KeySimpleImpl{
		parent: prev,
		value:  encryptedKey,
		aad:    keyAad,
	}, nil
}

// Decrypt decrypts data with chained keys
func Decrypt(key KeySimple, data, aad []byte) ([]byte, error) {
	decryptedKey, err := DecryptKeyChain(key)
	if err != nil {
		return nil, err
	}

	decryptedData, err := DecryptWithRandNonce(decryptedKey, data, aad)
	if err != nil {
		return nil, err
	}

	return decryptedData, nil
}

// Encrypt encrypts data with chained keys
func Encrypt(key KeySimple, data, aad []byte) ([]byte, error) {
	decryptedKey, err := DecryptKeyChain(key)
	if err != nil {
		return nil, err
	}

	encryptedData, err := EncryptWithRandNonce(decryptedKey, data, aad)
	if err != nil {
		return nil, err
	}

	return encryptedData, nil
}
