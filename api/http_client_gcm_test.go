package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cli/cli/v2/pkg/auth"
	"github.com/cli/cli/v2/pkg/iostreams"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const gcmDummyToken = "gho_GCMDUMMY000000000000000000000000"

type failClosedError struct{ failClosed bool }

func (e failClosedError) Error() string    { return "no credential from Git Credential Manager" }
func (e failClosedError) FailClosed() bool { return e.failClosed }

// gcmConfig is a refreshing config whose credential lookup returns err for every host.
type gcmConfig struct {
	token string
	err   error
}

func (c gcmConfig) ActiveTokenWithRefresh(string) (auth.Credential, auth.RefreshStatus, error) {
	return auth.Credential{Token: c.token}, auth.RefreshStatusInapplicable, c.err
}

func (c gcmConfig) HostForAPIHost(string) (string, bool) { return "", false }

func TestHTTPClientFailsClosedWithoutCredential(t *testing.T) {
	called := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	client, err := NewHTTPClient(HTTPClientOptions{RefreshingConfig: gcmConfig{err: failClosedError{failClosed: true}}})
	require.NoError(t, err)

	req, err := http.NewRequest("GET", ts.URL, strings.NewReader("body"))
	require.NoError(t, err)
	_, err = client.Do(req)

	var fc failClosedError
	require.True(t, errors.As(err, &fc))
	assert.False(t, called, "the request must not be sent without a credential")
}

func TestHTTPClientSendsUnapprovedHostRequestsUnauthenticated(t *testing.T) {
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	client, err := NewHTTPClient(HTTPClientOptions{RefreshingConfig: gcmConfig{err: failClosedError{failClosed: false}}})
	require.NoError(t, err)

	res, err := client.Get(ts.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, res.StatusCode)
	assert.Empty(t, gotAuth)
}

func TestHTTPClientDebugLogDoesNotContainToken(t *testing.T) {
	t.Setenv("GH_DEBUG", "api")
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts.Close()

	ios, _, stdout, stderr := iostreams.Test()
	client, err := NewHTTPClient(HTTPClientOptions{
		Log:              ios.ErrOut,
		RefreshingConfig: gcmConfig{token: gcmDummyToken},
	})
	require.NoError(t, err)

	res, err := client.Get(ts.URL)
	require.NoError(t, err)
	res.Body.Close()

	assert.Equal(t, "token "+gcmDummyToken, gotAuth, "the credential is sent to the API")
	assert.Contains(t, stderr.String(), "Authorization", "the verbose log is enabled")
	assert.NotContains(t, stderr.String(), gcmDummyToken)
	assert.NotContains(t, stdout.String(), gcmDummyToken)
}
