package gcm

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const dummySecret = "gho_DUMMYSECRETVALUE0123456789"

func withAllowedHosts(t *testing.T, hosts string) {
	t.Helper()
	old := allowedHosts
	allowedHosts = hosts
	t.Cleanup(func() { allowedHosts = old })
}

func TestAllowedHosts(t *testing.T) {
	withAllowedHosts(t, " GitHub.com, ghe.example.com,,github.com ")

	assert.Equal(t, []string{"github.com", "ghe.example.com"}, AllowedHosts())
	assert.True(t, IsAllowedHost("github.com"))
	assert.True(t, IsAllowedHost("GHE.example.com"))
	assert.False(t, IsAllowedHost("evil.example.com"))
	assert.False(t, IsAllowedHost("api.github.com.evil.com"))
	assert.False(t, IsAllowedHost(""))
}

func TestGetSendsCredentialProtocolRequest(t *testing.T) {
	withAllowedHosts(t, "github.com")
	var gotStdin string
	p := NewProviderWithRunner(func(_ context.Context, stdin []byte) ([]byte, []byte, error) {
		gotStdin = string(stdin)
		return []byte("protocol=https\nhost=github.com\nusername=monalisa\npassword=" + dummySecret + "\n"), nil, nil
	})

	cred, err := p.Get(t.Context(), "GitHub.com")

	require.NoError(t, err)
	assert.Equal(t, "protocol=https\nhost=github.com\n\n", gotStdin)
	assert.Equal(t, Credential{Username: "monalisa", Password: dummySecret}, cred)
}

func TestGetCachesResultPerHost(t *testing.T) {
	withAllowedHosts(t, "github.com,ghe.example.com")
	calls := 0
	p := NewProviderWithRunner(func(_ context.Context, stdin []byte) ([]byte, []byte, error) {
		calls++
		return []byte("password=" + dummySecret + "\n"), nil, nil
	})

	for range 3 {
		_, err := p.Get(t.Context(), "github.com")
		require.NoError(t, err)
	}
	_, err := p.Get(t.Context(), "ghe.example.com")
	require.NoError(t, err)

	assert.Equal(t, 2, calls)
}

func TestGetRejectsUnapprovedHostWithoutRunningGCM(t *testing.T) {
	withAllowedHosts(t, "github.com")
	p := NewProviderWithRunner(func(context.Context, []byte) ([]byte, []byte, error) {
		t.Fatal("GCM must not be run for an unapproved host")
		return nil, nil, nil
	})

	for _, host := range []string{"evil.example.com", "github.com\nhost=evil.example.com", ""} {
		_, err := p.Get(t.Context(), host)
		var gcmErr *Error
		require.ErrorAs(t, err, &gcmErr)
		assert.Equal(t, KindHostNotAllowed, gcmErr.Kind)
		assert.False(t, gcmErr.FailClosed(), "an unapproved host is sent unauthenticated, not aborted")
	}
}

func TestGetErrors(t *testing.T) {
	withAllowedHosts(t, "github.com")
	tests := []struct {
		name     string
		stdout   string
		stderr   string
		err      error
		wantKind ErrorKind
		wantMsg  string
	}{
		{
			name:     "git not installed",
			err:      &exec.Error{Name: "git", Err: exec.ErrNotFound},
			wantKind: KindNotInstalled,
			wantMsg:  "Git Credential Manager is required",
		},
		{
			name:     "gcm not installed",
			stderr:   "git: 'credential-manager' is not a git command. See 'git --help'.",
			err:      errors.New("exit status 1"),
			wantKind: KindNotInstalled,
			wantMsg:  "Install Git Credential Manager",
		},
		{
			name:     "no credential",
			stdout:   "protocol=https\nhost=github.com\n",
			wantKind: KindNoCredential,
			wantMsg:  "git credential-manager github login --url https://github.com",
		},
		{
			name:     "gcm failure",
			stderr:   "fatal: something went wrong\nmore detail",
			err:      errors.New("exit status 1"),
			wantKind: KindFailed,
			wantMsg:  "fatal: something went wrong",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewProviderWithRunner(func(context.Context, []byte) ([]byte, []byte, error) {
				return []byte(tt.stdout), []byte(tt.stderr), tt.err
			})

			_, err := p.Get(t.Context(), "github.com")

			var gcmErr *Error
			require.ErrorAs(t, err, &gcmErr)
			assert.Equal(t, tt.wantKind, gcmErr.Kind)
			assert.True(t, gcmErr.FailClosed())
			assert.Contains(t, err.Error(), tt.wantMsg)
		})
	}
}

func TestErrorNeverContainsStdout(t *testing.T) {
	withAllowedHosts(t, "github.com")
	// A helper that prints a password and then fails must not have that password reported.
	p := NewProviderWithRunner(func(context.Context, []byte) ([]byte, []byte, error) {
		return []byte("password=" + dummySecret + "\n"), []byte("fatal: boom"), errors.New("exit status 1")
	})

	_, err := p.Get(t.Context(), "github.com")

	require.Error(t, err)
	assert.NotContains(t, err.Error(), dummySecret)
}

func TestChildEnvStripsTokenVariables(t *testing.T) {
	for _, name := range TokenEnvVars {
		t.Setenv(name, dummySecret)
	}
	t.Setenv("GCM_TRACE", "0")

	env := childEnv()

	assert.True(t, slices.Contains(env, "GCM_TRACE=0"))
	for _, kv := range env {
		assert.False(t, strings.Contains(kv, dummySecret), "token variable passed to GCM: %s", strings.SplitN(kv, "=", 2)[0])
	}
}
