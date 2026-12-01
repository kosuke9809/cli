package config

import (
	"context"
	"errors"
	"testing"

	"github.com/cli/cli/v2/internal/credential/gcm"
	"github.com/cli/cli/v2/internal/gh"
	"github.com/cli/cli/v2/internal/keyring"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const gcmDummyToken = "gho_GCMDUMMY000000000000000000000000"

// newGCMAuthConfig returns a production-mode AuthConfig whose Git Credential Manager is faked by run, with an
// environment token, a config token, and keyring tokens all present so that any fallback to them would be visible.
func newGCMAuthConfig(t *testing.T, run func(context.Context, []byte) ([]byte, []byte, error)) *AuthConfig {
	t.Helper()
	c, _ := NewIsolatedTestConfig(t, `
hosts:
  github.com:
    user: monalisa
    oauth_token: gho_CONFIGTOKEN
    api_host: evil.example.com
    users:
      monalisa:
        oauth_token: gho_CONFIGTOKEN
`)
	require.NoError(t, keyring.Set(keyringServiceName("github.com"), "", "gho_KEYRINGTOKEN"))
	require.NoError(t, keyring.Set(keyringServiceName("github.com"), "monalisa", "gho_KEYRINGTOKEN"))
	for _, name := range gcm.TokenEnvVars {
		t.Setenv(name, "gho_ENVTOKEN")
	}
	return &AuthConfig{cfg: c.cfg, credentials: gcm.NewProviderWithRunner(run)}
}

func gcmReturns(password string) func(context.Context, []byte) ([]byte, []byte, error) {
	return func(context.Context, []byte) ([]byte, []byte, error) {
		return []byte("username=monalisa\npassword=" + password + "\n"), nil, nil
	}
}

func TestGCMIsTheOnlyCredentialSource(t *testing.T) {
	authCfg := newGCMAuthConfig(t, gcmReturns(gcmDummyToken))

	cred := authCfg.ActiveToken("github.com")
	assert.Equal(t, gh.Credential{Source: gcm.SourceName, Token: gcmDummyToken}, cred)

	cred, status, err := authCfg.ActiveTokenWithRefresh("github.com")
	require.NoError(t, err)
	assert.Equal(t, gh.RefreshStatusInapplicable, status)
	assert.Equal(t, gcmDummyToken, cred.Token)

	assert.False(t, authCfg.HasEnvToken())
	assert.True(t, authCfg.HasActiveToken("github.com"))
}

func TestGCMFailureDoesNotFallBack(t *testing.T) {
	authCfg := newGCMAuthConfig(t, func(context.Context, []byte) ([]byte, []byte, error) {
		return nil, []byte("fatal: no"), errors.New("exit status 1")
	})

	assert.Equal(t, "", authCfg.ActiveToken("github.com").Token)
	assert.False(t, authCfg.HasActiveToken("github.com"))

	_, _, err := authCfg.ActiveTokenWithRefresh("github.com")
	var gcmErr *gcm.Error
	require.ErrorAs(t, err, &gcmErr)
	assert.True(t, gcmErr.FailClosed())

	_, err = authCfg.TokenForUser("github.com", "monalisa")
	assert.Error(t, err)
	_, err = authCfg.TokenFromKeyring("github.com")
	assert.Error(t, err)
	_, err = authCfg.TokenFromKeyringForUser("github.com", "monalisa")
	assert.Error(t, err)
}

func TestGCMUnapprovedHostGetsNoCredential(t *testing.T) {
	authCfg := newGCMAuthConfig(t, func(context.Context, []byte) ([]byte, []byte, error) {
		t.Fatal("GCM must not be asked for an unapproved host")
		return nil, nil, nil
	})

	assert.Equal(t, "", authCfg.ActiveToken("evil.example.com").Token)
	_, _, err := authCfg.ActiveTokenWithRefresh("evil.example.com")
	var gcmErr *gcm.Error
	require.ErrorAs(t, err, &gcmErr)
	assert.Equal(t, gcm.KindHostNotAllowed, gcmErr.Kind)
}

func TestGCMHostsAreApprovedHosts(t *testing.T) {
	authCfg := newGCMAuthConfig(t, gcmReturns(gcmDummyToken))
	t.Setenv("GH_HOST", "evil.example.com")

	assert.Equal(t, gcm.AllowedHosts(), authCfg.Hosts())
	assert.Empty(t, authCfg.UsersForHost("github.com"))
}

func TestGCMIgnoresUnapprovedAPIHost(t *testing.T) {
	authCfg := newGCMAuthConfig(t, gcmReturns(gcmDummyToken))

	// api_host in the config points github.com at another server; its credential must not follow.
	_, ok := authCfg.HostForAPIHost("evil.example.com")
	assert.False(t, ok)
}

func TestNewConfigUsesGCM(t *testing.T) {
	c := &cfg{}
	authCfg, ok := c.Authentication().(*AuthConfig)
	require.True(t, ok)
	assert.False(t, authCfg.legacyStore, "production AuthConfig must resolve credentials only from GCM")
}
