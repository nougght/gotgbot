package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
)

type (
	Key interface {
		Parent() Key
		Value() []byte
		AAD() []byte
	}
	KeySimple struct {
		parent Key
		value  []byte
		aad    []byte
	}
)

func (k KeySimple) Parent() Key {
	return k.parent
}
func (k KeySimple) Value() []byte {
	return k.value
}
func (k KeySimple) AAD() []byte {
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
func DecryptKeyChain(key Key) ([]byte, error) {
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

func EncryptDataWithNewKey(prev Key, keyAad []byte, data []byte, aad []byte) ([]byte, Key, error) {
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

	return encryptedData, KeySimple{
		parent: prev,
		value:  encryptedKey,
		aad:    keyAad,
	}, nil
}

// Decrypt decrypts data with chained keys
func Decrypt(key Key, data, aad []byte) ([]byte, error) {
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
func Encrypt(key Key, data, aad []byte) ([]byte, error) {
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
