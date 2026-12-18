package utils

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testKey(fill byte) []byte {
	return bytes.Repeat([]byte{fill}, 32)
}

func TestSecretBox_RoundTrip(t *testing.T) {
	sealed, err := SealSecret(testKey(1), "github_pat_example")
	require.NoError(t, err)
	assert.NotContains(t, sealed, "github_pat_example")

	opened, err := OpenSecret(testKey(1), sealed)
	require.NoError(t, err)
	assert.Equal(t, "github_pat_example", opened)
}

// Every seal uses a fresh nonce, so the same token never produces the same text.
func TestSecretBox_FreshNonce(t *testing.T) {
	a, err := SealSecret(testKey(1), "same")
	require.NoError(t, err)
	b, err := SealSecret(testKey(1), "same")
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
}

// A changed key must not open old secrets - the caller asks the user to reconnect.
func TestSecretBox_WrongKeyFails(t *testing.T) {
	sealed, err := SealSecret(testKey(1), "github_pat_example")
	require.NoError(t, err)

	_, err = OpenSecret(testKey(2), sealed)
	assert.ErrorIs(t, err, ErrSecretUnreadable)
}

func TestSecretBox_TamperedOrGarbageFails(t *testing.T) {
	_, err := OpenSecret(testKey(1), "not base64 at all !!")
	assert.ErrorIs(t, err, ErrSecretUnreadable)

	_, err = OpenSecret(testKey(1), "")
	assert.ErrorIs(t, err, ErrSecretUnreadable)
}

func TestSecretBox_RejectsShortKey(t *testing.T) {
	_, err := SealSecret([]byte("short"), "x")
	assert.Error(t, err)
}
