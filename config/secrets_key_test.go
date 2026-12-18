package config

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSecretsKey_ValidKeyEnablesSecrets(t *testing.T) {
	t.Setenv("WAKAPI_SECRETS_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	cfg := Load("", "")

	assert.Equal(t, SecretsKeyOK, cfg.Security.SecretsKeyStatus())
	assert.Len(t, cfg.Security.SecretsKeyBytes, 32)
}

func TestSecretsKey_MissingKeyDisablesSecrets(t *testing.T) {
	t.Setenv("WAKAPI_SECRETS_KEY", "")
	cfg := Load("", "")

	assert.Equal(t, SecretsKeyMissing, cfg.Security.SecretsKeyStatus())
	assert.Nil(t, cfg.Security.SecretsKeyBytes)
}

// A key of the wrong length or no base64 at all switches the feature off instead of
// being stretched or padded into something that only looks like a key.
func TestSecretsKey_InvalidKeyDisablesSecrets(t *testing.T) {
	for _, value := range []string{
		"not-base64-!!",
		base64.StdEncoding.EncodeToString([]byte("too short")),
	} {
		t.Setenv("WAKAPI_SECRETS_KEY", value)
		cfg := Load("", "")

		assert.Equal(t, SecretsKeyInvalid, cfg.Security.SecretsKeyStatus(), value)
		assert.Nil(t, cfg.Security.SecretsKeyBytes, value)
	}
}

// The key is independent of the other secrets: a password salt or cookie key never
// turns secrets on.
func TestSecretsKey_NotDerivedFromOtherSecrets(t *testing.T) {
	t.Setenv("WAKAPI_SECRETS_KEY", "")
	t.Setenv("WAKAPI_PASSWORD_SALT", strings.Repeat("s", 32))
	t.Setenv("WAKAPI_COOKIE_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("c", 32))))
	cfg := Load("", "")

	assert.Equal(t, SecretsKeyMissing, cfg.Security.SecretsKeyStatus())
	assert.Nil(t, cfg.Security.SecretsKeyBytes)
}
