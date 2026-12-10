package aiProviderKey

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testEncryptionKey    = "ZTJlLWFzc2Vzc21lbnQta2V5LW5vdC1hLXNlY3JldCE="
	rotatedEncryptionKey = "cm90YXRlZC1hc3Nlc3NtZW50LXRlc3Qta2V5LTAwMDA="
	testProviderKey      = "logos-test-key-abcd"
)

func newTestBox(t *testing.T, keyRing string) *Box {
	t.Helper()
	t.Setenv(encryptionKeysEnv, keyRing)
	box, err := NewBox()
	require.NoError(t, err)
	return box
}

func TestSealRoundTrip(t *testing.T) {
	box := newTestBox(t, "1:"+testEncryptionKey)
	coursePhaseID := uuid.New()

	sealed, err := box.Seal(coursePhaseID, testProviderKey)
	require.NoError(t, err)
	assert.NotContains(t, string(sealed), testProviderKey)
	assert.Equal(t, byte(1), sealed[0], "the sealed key starts with its key version")

	opened, err := box.Open(coursePhaseID, sealed)
	require.NoError(t, err)
	assert.Equal(t, testProviderKey, opened)
}

func TestSealUsesAFreshNonce(t *testing.T) {
	box := newTestBox(t, "1:"+testEncryptionKey)
	coursePhaseID := uuid.New()

	first, err := box.Seal(coursePhaseID, testProviderKey)
	require.NoError(t, err)
	second, err := box.Seal(coursePhaseID, testProviderKey)
	require.NoError(t, err)
	assert.NotEqual(t, first, second)
}

func TestOpenRejectsTheKeyOfAnotherPhase(t *testing.T) {
	box := newTestBox(t, "1:"+testEncryptionKey)

	sealed, err := box.Seal(uuid.New(), testProviderKey)
	require.NoError(t, err)
	_, err = box.Open(uuid.New(), sealed)
	assert.Error(t, err)
}

func TestOpenRejectsATamperedKey(t *testing.T) {
	box := newTestBox(t, "1:"+testEncryptionKey)
	coursePhaseID := uuid.New()

	sealed, err := box.Seal(coursePhaseID, testProviderKey)
	require.NoError(t, err)
	sealed[len(sealed)-1] ^= 0xff
	_, err = box.Open(coursePhaseID, sealed)
	assert.Error(t, err)
}

func TestOpenRejectsShortInput(t *testing.T) {
	box := newTestBox(t, "1:"+testEncryptionKey)

	_, err := box.Open(uuid.New(), nil)
	assert.ErrorIs(t, err, ErrShortCiphertext)
	_, err = box.Open(uuid.New(), []byte{1, 2, 3})
	assert.ErrorIs(t, err, ErrShortCiphertext)
}

func TestRotationOpensOldKeysAndSealsWithTheNewest(t *testing.T) {
	coursePhaseID := uuid.New()
	sealedWithOne, err := newTestBox(t, "1:"+testEncryptionKey).Seal(coursePhaseID, testProviderKey)
	require.NoError(t, err)

	rotated := newTestBox(t, "1:"+testEncryptionKey+",2:"+rotatedEncryptionKey)
	opened, err := rotated.Open(coursePhaseID, sealedWithOne)
	require.NoError(t, err)
	assert.Equal(t, testProviderKey, opened)

	sealedWithTwo, err := rotated.Seal(coursePhaseID, testProviderKey)
	require.NoError(t, err)
	assert.Equal(t, byte(2), sealedWithTwo[0])

	_, err = newTestBox(t, "2:"+rotatedEncryptionKey).Open(coursePhaseID, sealedWithOne)
	assert.ErrorIs(t, err, ErrUnknownKeyVersion, "a version dropped from the ring no longer opens")
}

func TestNewBoxRejectsInvalidKeyRings(t *testing.T) {
	t.Setenv("DEBUG", "false")
	tests := map[string]string{
		"empty":              "",
		"no version":         testEncryptionKey,
		"version zero":       "0:" + testEncryptionKey,
		"version too large":  "256:" + testEncryptionKey,
		"not base64":         "1:not-base64!",
		"short key":          "1:c2hvcnQ=",
		"duplicate version":  "1:" + testEncryptionKey + ",1:" + rotatedEncryptionKey,
		"public placeholder": "1:" + placeholderEncryptionKey,
	}
	for name, keyRing := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv(encryptionKeysEnv, keyRing)
			_, err := NewBox()
			assert.Error(t, err)
		})
	}
}

func TestNewBoxAcceptsThePlaceholderOnlyInDebug(t *testing.T) {
	t.Setenv(encryptionKeysEnv, "1:"+placeholderEncryptionKey)

	t.Setenv("DEBUG", "false")
	_, err := NewBox()
	assert.ErrorIs(t, err, ErrPlaceholderKey)

	t.Setenv("DEBUG", "true")
	_, err = NewBox()
	assert.NoError(t, err)
}

func TestNewBoxRejectsOtherSpellingsOfThePlaceholder(t *testing.T) {
	t.Setenv("DEBUG", "false")
	spellings := map[string]string{
		"inner newline":         placeholderEncryptionKey[:10] + "\n" + placeholderEncryptionKey[10:],
		"inner carriage return": placeholderEncryptionKey[:20] + "\r\n" + placeholderEncryptionKey[20:],
	}
	for name, spelling := range spellings {
		t.Run(name, func(t *testing.T) {
			t.Setenv(encryptionKeysEnv, "1:"+spelling)
			_, err := NewBox()
			assert.ErrorIs(t, err, ErrPlaceholderKey)
		})
	}
}
