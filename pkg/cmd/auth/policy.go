package auth

import (
	"fmt"

	"github.com/spf13/cobra"
)

// disabledSubcommands are the `gh auth` subcommands that store, print, or switch credentials. Credentials are owned
// by Git Credential Manager in this fork, so they are kept for help and argument compatibility but always fail.
var disabledSubcommands = []string{"login", "logout", "refresh", "switch", "token", "setup-git", "git-credential"}

// disableByPolicy replaces the run behaviour of the named subcommands of cmd with an error. Cobra exits non-zero.
func disableByPolicy(cmd *cobra.Command) {
	for _, sub := range cmd.Commands() {
		for _, name := range disabledSubcommands {
			if sub.Name() == name {
				disableCommand(sub)
			}
		}
	}
}

func disableCommand(cmd *cobra.Command) {
	path := cmd.CommandPath()
	cmd.PreRunE = nil
	cmd.PreRun = nil
	cmd.Run = nil
	cmd.RunE = func(*cobra.Command, []string) error {
		return PolicyError(path)
	}
	cmd.Long = fmt.Sprintf("%s\n\nThis command is disabled: GitHub credentials are managed by Git Credential Manager.", cmd.Short)
}

// PolicyError is returned by commands that are disabled by the credential policy of this fork.
func PolicyError(command string) error {
	return fmt.Errorf("`%s` is disabled: GitHub credentials are managed by Git Credential Manager (git credential-manager)", command)
}
