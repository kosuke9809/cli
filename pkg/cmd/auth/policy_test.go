package auth

import (
	"bytes"
	"testing"

	"github.com/cli/cli/v2/internal/telemetry"
	"github.com/cli/cli/v2/pkg/cmdutil"
	"github.com/cli/cli/v2/pkg/iostreams"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredentialCommandsAreDisabled(t *testing.T) {
	tests := []struct {
		args    []string
		command string
	}{
		{[]string{"token"}, "auth token"},
		{[]string{"token", "--hostname", "github.com"}, "auth token"},
		{[]string{"login", "--with-token"}, "auth login"},
		{[]string{"login", "--web"}, "auth login"},
		{[]string{"logout"}, "auth logout"},
		{[]string{"refresh", "-s", "repo"}, "auth refresh"},
		{[]string{"switch"}, "auth switch"},
		{[]string{"setup-git"}, "auth setup-git"},
		{[]string{"git-credential", "get"}, "auth git-credential"},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			ios, stdin, stdout, stderr := iostreams.Test()
			stdin.WriteString("gho_SHOULDNOTBEREAD\n")
			f := &cmdutil.Factory{IOStreams: ios}
			cmd := NewCmdAuth(f, &telemetry.NoOpService{})
			// The gh root command registers --help without a shorthand so -h can mean --hostname.
			cmd.PersistentFlags().BoolP("help", "x", false, "")
			cmd.SetArgs(tt.args)
			cmd.SetIn(&bytes.Buffer{})
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})

			_, err := cmd.ExecuteC()

			require.Error(t, err)
			assert.Contains(t, err.Error(), "`"+tt.command+"` is disabled")
			assert.Empty(t, stdout.String())
			assert.Empty(t, stderr.String())
		})
	}
}

func TestStatusIsNotDisabled(t *testing.T) {
	cmd := NewCmdAuth(&cmdutil.Factory{IOStreams: iostreams.System()}, &telemetry.NoOpService{})
	status, _, err := cmd.Find([]string{"status"})
	require.NoError(t, err)
	assert.NotContains(t, status.Long, "This command is disabled")
}
