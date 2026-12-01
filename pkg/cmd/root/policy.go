package root

import (
	"fmt"

	"github.com/cli/cli/v2/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// extensionsEnabled reports whether gh extensions may be managed or run. Extensions run arbitrary executables that
// can obtain credentials, so they stay disabled until they pass a security review.
const extensionsEnabled = false

// disableCommandTree makes cmd and all of its subcommands fail with reason, keeping their flags and help intact for
// compatibility. Cobra exits non-zero.
func disableCommandTree(cmd *cobra.Command, reason string) *cobra.Command {
	// Report the policy rather than asking the user to authenticate first.
	cmdutil.DisableAuthCheck(cmd)
	cmd.PreRunE = nil
	cmd.PreRun = nil
	cmd.Run = nil
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return fmt.Errorf("`%s` is disabled: %s", c.CommandPath(), reason)
	}
	for _, sub := range cmd.Commands() {
		disableCommandTree(sub, reason)
	}
	return cmd
}
