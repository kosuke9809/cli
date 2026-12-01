package root

import (
	"bytes"
	"testing"

	"github.com/cli/cli/v2/internal/browser"
	"github.com/cli/cli/v2/internal/config"
	"github.com/cli/cli/v2/internal/gh"
	"github.com/cli/cli/v2/internal/telemetry"
	"github.com/cli/cli/v2/pkg/cmdutil"
	"github.com/cli/cli/v2/pkg/extensions"
	"github.com/cli/cli/v2/pkg/iostreams"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtensionCommandIsDisabled(t *testing.T) {
	for _, args := range [][]string{
		{"extension"},
		{"extension", "list"},
		{"ext", "install", "owner/gh-ext"},
		{"extension", "exec", "ext"},
		{"extensions", "browse"},
	} {
		t.Run(args[0]+" "+args[len(args)-1], func(t *testing.T) {
			ios, _, stdout, _ := iostreams.Test()
			em := &extensions.ExtensionManagerMock{
				ListFunc: func() []extensions.Extension { return nil },
			}
			f := &cmdutil.Factory{
				IOStreams:        ios,
				Config:           func() (gh.Config, error) { return config.NewMockConfig(), nil },
				Browser:          &browser.Stub{},
				ExtensionManager: em,
			}
			cmd, err := NewCmdRoot(f, &telemetry.NoOpService{}, "", "")
			require.NoError(t, err)
			cmd.SetArgs(args)
			cmd.SetIn(&bytes.Buffer{})
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})

			_, err = cmd.ExecuteC()

			require.Error(t, err)
			assert.Contains(t, err.Error(), "is disabled: extensions are not permitted")
			assert.Empty(t, stdout.String())
			assert.Empty(t, em.InstallCalls())
			assert.Empty(t, em.DispatchCalls())
		})
	}
}
