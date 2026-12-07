package aiProviderKey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
)

const encryptionKeysEnv = "ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS"

// Shipped in the public .env templates, so only accepted with DEBUG=true.
const placeholderEncryptionKey = "bG9jYWwtYXNzZXNzbWVudC1rZXktbm90LXNlY3JldCE="

var (
	ErrNoEncryptionKeys     = errors.New(encryptionKeysEnv + " is not set, but AI_ENABLED=true needs it to store the Logos keys")
	ErrPlaceholderKey       = errors.New(encryptionKeysEnv + " still holds the placeholder from .env.template, which is public; generate a key with: openssl rand -base64 32")
	ErrShortCiphertext      = errors.New("sealed provider key too short")
	ErrUnknownKeyVersion    = errors.New("sealed provider key uses an unknown key version")
	errMalformedKeyRingItem = errors.New(encryptionKeysEnv + " entries must look like <version 1-255>:<base64 key>")
)

// Box seals with the highest key version and opens by the version byte that leads every sealed
// key, so a rotation only adds a version and needs no migration.
type Box struct {
	aeads   map[byte]cipher.AEAD
	current byte
}

// NewBox reads ASSESSMENT_PROVIDER_KEY_ENCRYPTION_KEYS as "1:<key>,2:<key>", each key base64 of
// 32 bytes.
func NewBox() (*Box, error) {
	raw := promptSDK.GetEnv(encryptionKeysEnv, "")
	if strings.TrimSpace(raw) == "" {
		return nil, ErrNoEncryptionKeys
	}
	box := &Box{aeads: map[byte]cipher.AEAD{}}
	for _, entry := range strings.Split(raw, ",") {
		version, key, err := parseKeyRingEntry(strings.TrimSpace(entry))
		if err != nil {
			return nil, err
		}
		if _, duplicate := box.aeads[version]; duplicate {
			return nil, fmt.Errorf("%s lists key version %d twice", encryptionKeysEnv, version)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		if box.aeads[version], err = cipher.NewGCM(block); err != nil {
			return nil, err
		}
		box.current = max(box.current, version)
	}
	return box, nil
}

func parseKeyRingEntry(entry string) (byte, []byte, error) {
	rawVersion, rawKey, ok := strings.Cut(entry, ":")
	version, err := strconv.ParseUint(rawVersion, 10, 8)
	if !ok || err != nil || version == 0 {
		return 0, nil, errMalformedKeyRingItem
	}
	key, err := base64.StdEncoding.DecodeString(rawKey)
	if err != nil {
		return 0, nil, errMalformedKeyRingItem
	}
	// Compared after decoding, since the decoder skips newlines and so accepts other spellings.
	if base64.StdEncoding.EncodeToString(key) == placeholderEncryptionKey && promptSDK.GetEnv("DEBUG", "false") != "true" {
		return 0, nil, ErrPlaceholderKey
	}
	if len(key) != 32 {
		return 0, nil, fmt.Errorf("%s key version %d must decode to exactly 32 bytes", encryptionKeysEnv, version)
	}
	return byte(version), key, nil
}

// Seal binds the sealed key to its course phase, so a sealed key copied into another phase's row
// does not open.
func (b *Box) Seal(coursePhaseID uuid.UUID, providerKey string) ([]byte, error) {
	aead := b.aeads[b.current]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := append([]byte{b.current}, nonce...)
	return aead.Seal(sealed, nonce, []byte(providerKey), coursePhaseID[:]), nil
}

func (b *Box) Open(coursePhaseID uuid.UUID, sealed []byte) (string, error) {
	if len(sealed) == 0 {
		return "", ErrShortCiphertext
	}
	aead, ok := b.aeads[sealed[0]]
	if !ok {
		return "", ErrUnknownKeyVersion
	}
	nonceEnd := 1 + aead.NonceSize()
	if len(sealed) < nonceEnd {
		return "", ErrShortCiphertext
	}
	plaintext, err := aead.Open(nil, sealed[1:nonceEnd], sealed[nonceEnd:], coursePhaseID[:])
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}
