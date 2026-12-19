package util

import (
	"fmt"
	"log"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncodeDecodeStr(t *testing.T) {
	key := Gen32()
	require.Equal(t, 32, len(key))

	str := EncodeBytesStr(key)
	log.Println(str)

	decoded, err := DecodeBytesStr(str)
	require.NoError(t, err)
	require.Equal(t, key, decoded)
}

func TestEncryptDecryptChained(t *testing.T) {
	rootKey := Gen32()
	data := []byte("some secret data")
	chainLen := 5
	keys := make([]KeySimpleImpl, 1, chainLen)
	keys[0] = KeySimpleImpl{
		value: rootKey,
	}
	for i := 1; i < chainLen; i++ {
		newKey := Gen32()
		aad := []byte(fmt.Sprintf("aad-%d", i))
		encrypted, err := Encrypt(keys[i-1], newKey, aad)
		require.NoError(t, err)
		keys = append(keys, KeySimpleImpl{
			value:  encrypted,
			parent: keys[i-1],
			aad:    aad,
		})
	}

	dataAad := []byte("data-aad")
	encryptedData, err := Encrypt(keys[len(keys)-1], data, dataAad)
	require.NoError(t, err)

	decrypted, err := Decrypt(keys[len(keys)-1], encryptedData, dataAad)
	require.NoError(t, err)
	require.Equal(t, data, decrypted)
}

func TestEncryptWithNewKey(t *testing.T) {
	rootKey := Gen32()
	data := []byte("some secret data")
	chainLen := 5
	keys := make([]KeySimpleImpl, 1, chainLen)
	keys[0] = KeySimpleImpl{
		value: rootKey,
	}
	for i := 1; i < chainLen; i++ {
		newKey := Gen32()
		aad := []byte(fmt.Sprintf("aad-%d", i))
		encrypted, err := Encrypt(keys[i-1], newKey, aad)
		require.NoError(t, err)
		keys = append(keys, KeySimpleImpl{
			value:  encrypted,
			parent: keys[i-1],
			aad:    aad,
		})
	}

	keyAad := []byte("new-key-aad")
	dataAad := []byte("data-aad")
	encryptedData, key, err := EncryptDataWithNewKey(keys[len(keys)-1], keyAad, data, dataAad)
	require.NoError(t, err)

	decrypted, err := Decrypt(key, encryptedData, dataAad)
	require.NoError(t, err)
	require.Equal(t, data, decrypted)
}
