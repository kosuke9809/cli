// Package gcm obtains GitHub credentials from Git Credential Manager (GCM).
//
// It is the only credential source of this fork of gh. Credentials are
// requested from GCM with the Git credential helper protocol, held only in
// process memory for the lifetime of the command, and never written to the
// environment, configuration files, or any output stream.
package gcm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// allowedHosts is the comma-separated list of GitHub hosts that credentials
// may be requested for and sent to. It is a build-time setting rather than an
// environment variable or config key so that a distributed binary enforces the
// approved host list. Override it with:
//
//	-ldflags "-X github.com/cli/cli/v2/internal/credential/gcm.allowedHosts=github.com,ghe.example.com"
var allowedHosts = "github.com"

// SourceName is reported as the credential source, for example by `gh auth status`.
const SourceName = "git-credential-manager"

// ErrorKind classifies a failure to obtain a credential.
type ErrorKind int

const (
	// KindHostNotAllowed means the host is not in the approved host list.
	KindHostNotAllowed ErrorKind = iota + 1
	// KindNotInstalled means git or Git Credential Manager could not be found.
	KindNotInstalled
	// KindNoCredential means GCM returned no credential for the host.
	KindNoCredential
	// KindFailed means GCM failed for another reason.
	KindFailed
)

// Error describes why a credential could not be obtained. It never contains
// credential material.
type Error struct {
	Host   string
	Kind   ErrorKind
	detail string
}

func (e *Error) Error() string {
	switch e.Kind {
	case KindHostNotAllowed:
		return fmt.Sprintf("host %q is not an approved GitHub host; credentials will not be requested or sent", e.Host)
	case KindNotInstalled:
		return fmt.Sprintf("Git Credential Manager is required to authenticate to %s but could not be run: %s\nInstall Git Credential Manager: https://github.com/git-ecosystem/git-credential-manager", e.Host, e.detail)
	case KindNoCredential:
		return fmt.Sprintf("Git Credential Manager has no credential for %s.\nSign in with: git credential-manager github login --url https://%s", e.Host, e.Host)
	default:
		msg := fmt.Sprintf("failed to get a credential for %s from Git Credential Manager", e.Host)
		if e.detail != "" {
			msg += ": " + e.detail
		}
		return msg
	}
}

// FailClosed reports that a request must not proceed without a credential.
// The API client checks for this method to abort a request rather than
// silently sending it unauthenticated.
func (e *Error) FailClosed() bool {
	return e.Kind != KindHostNotAllowed
}

// Credential is a credential returned by GCM.
type Credential struct {
	Username string
	Password string
}

// AllowedHosts returns the approved GitHub hosts.
func AllowedHosts() []string {
	var hosts []string
	for h := range strings.SplitSeq(allowedHosts, ",") {
		h = strings.ToLower(strings.TrimSpace(h))
		if h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// IsAllowedHost reports whether host is an approved GitHub host. host must
// already be normalized, for example "api.github.com" to "github.com".
func IsAllowedHost(host string) bool {
	return host != "" && slices.Contains(AllowedHosts(), strings.ToLower(host))
}

// runner executes `git credential-manager get` with the given stdin.
type runner func(ctx context.Context, stdin []byte) (stdout []byte, stderr []byte, err error)

// Provider requests credentials from GCM and caches the outcome per host for
// the lifetime of the process, so a command asks GCM at most once per host.
type Provider struct {
	run   runner
	mu    sync.Mutex
	cache map[string]result
}

type result struct {
	cred Credential
	err  error
}

// NewProvider returns a Provider that runs Git Credential Manager.
func NewProvider() *Provider {
	return &Provider{run: runGCM}
}

// NewProviderWithRunner returns a Provider that calls run in place of `git credential-manager get`. run receives the
// credential helper protocol request on stdin. It exists for tests.
func NewProviderWithRunner(run func(ctx context.Context, stdin []byte) (stdout []byte, stderr []byte, err error)) *Provider {
	return &Provider{run: run}
}

var (
	defaultOnce     sync.Once
	defaultProvider *Provider
)

// Default returns the process-wide Provider.
func Default() *Provider {
	defaultOnce.Do(func() { defaultProvider = NewProvider() })
	return defaultProvider
}

// Get returns the credential for host. It fails without contacting GCM when
// host is not approved.
func (p *Provider) Get(ctx context.Context, host string) (Credential, error) {
	host = strings.ToLower(host)
	if !IsAllowedHost(host) {
		return Credential{}, &Error{Host: host, Kind: KindHostNotAllowed}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if r, ok := p.cache[host]; ok {
		return r.cred, r.err
	}
	cred, err := p.fetch(ctx, host)
	if p.cache == nil {
		p.cache = map[string]result{}
	}
	p.cache[host] = result{cred: cred, err: err}
	return cred, err
}

func (p *Provider) fetch(ctx context.Context, host string) (Credential, error) {
	input := fmt.Sprintf("protocol=https\nhost=%s\n\n", host)
	stdout, stderr, err := p.run(ctx, []byte(input))
	if err != nil {
		var notFound *exec.Error
		if errors.As(err, &notFound) || bytes.Contains(stderr, []byte("is not a git command")) {
			return Credential{}, &Error{Host: host, Kind: KindNotInstalled, detail: firstLine(stderr, err)}
		}
		return Credential{}, &Error{Host: host, Kind: KindFailed, detail: firstLine(stderr, err)}
	}

	cred := parse(stdout)
	if cred.Password == "" {
		return Credential{}, &Error{Host: host, Kind: KindNoCredential}
	}
	return cred, nil
}

// parse reads the key=value response of the credential helper protocol.
func parse(out []byte) Credential {
	var cred Credential
	for line := range strings.SplitSeq(string(out), "\n") {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "=")
		if !ok {
			continue
		}
		switch key {
		case "username":
			cred.Username = value
		case "password":
			cred.Password = value
		}
	}
	return cred
}

// firstLine returns a short, printable description of a failure. GCM does not
// write credentials to stderr, and the output stream is never consulted here.
func firstLine(stderr []byte, err error) string {
	line, _, _ := strings.Cut(strings.TrimSpace(string(stderr)), "\n")
	if line == "" && err != nil {
		line = err.Error()
	}
	line = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, line)
	if len(line) > 200 {
		line = line[:200] + "..."
	}
	return line
}

// childEnv returns the environment for GCM. Token variables recognised by gh
// and GitHub tooling are removed because GCM does not need them.
func childEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(TokenEnvVars, strings.ToUpper(name))
	})
}

// TokenEnvVars are the environment variables upstream gh reads tokens from.
// This fork ignores them as a credential source.
var TokenEnvVars = []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}

// runGCM invokes GCM through git so that both a GCM on PATH and one bundled in
// Git's exec path (as Git for Windows ships it) are found. Only GCM is invoked;
// other configured credential helpers are deliberately not consulted.
func runGCM(ctx context.Context, stdin []byte) ([]byte, []byte, error) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, gitPath, "credential-manager", "get")
	cmd.Env = childEnv()
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}
