package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "tangled-cli",
	Short: "CLI for the Tangled decentralized git platform",
	Long: `tangled-cli lets you manage repositories on Tangled (tangled.org)
from your terminal — authenticate, create repos, and set up git remotes
without ever opening a browser after the first login.

Built on AT Protocol (the same protocol as Bluesky), so your identity
travels with you.`,
}

// Execute is the entry point called from main.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(loginCmd)
	rootCmd.AddCommand(logoutCmd)
	rootCmd.AddCommand(whoamiCmd)
	rootCmd.AddCommand(repoCmd)
}

// fatalf prints an error and exits with code 1.
func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
