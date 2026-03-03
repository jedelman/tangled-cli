package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/edelmanja/tangled-cli/internal/auth"
	"github.com/edelmanja/tangled-cli/internal/config"
	"github.com/pkg/browser"
	"github.com/spf13/cobra"
)

var loginCmd = &cobra.Command{
	Use:   "login [handle]",
	Short: "Authenticate with Tangled via your AT Protocol account",
	Long: `Log in to Tangled using your AT Protocol identity (e.g. your Bluesky handle).

This opens your browser to complete the OAuth PKCE flow. Your tokens are
stored securely in your OS config directory (~/.config/tangled-cli/config.json).`,
	Args:    cobra.MaximumNArgs(1),
	Example: "  tangled-cli login edelmanja.bsky.social",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		// Determine handle
		handle := ""
		if len(args) > 0 {
			handle = args[0]
		} else {
			// Check if already logged in
			cfg, err := config.Load()
			if err == nil && cfg.Handle != "" {
				handle = cfg.Handle
			}
		}

		if handle == "" {
			fmt.Print("Enter your AT Protocol handle (e.g. user.bsky.social): ")
			fmt.Scanln(&handle)
		}
		if handle == "" {
			return fmt.Errorf("handle is required")
		}

		fmt.Printf("Resolving PDS for %s...\n", handle)
		pdsEndpoint, err := auth.ResolvePDS(ctx, handle)
		if err != nil {
			return fmt.Errorf("could not resolve PDS: %w", err)
		}
		fmt.Printf("PDS: %s\n", pdsEndpoint)

		fmt.Println("Starting OAuth PKCE flow...")
		sess, authURL, err := auth.StartPKCE(ctx, pdsEndpoint)
		if err != nil {
			return fmt.Errorf("failed to prepare OAuth: %w", err)
		}

		fmt.Printf("\nOpening browser to:\n  %s\n\n", authURL)
		fmt.Println("If the browser doesn't open, copy the URL above and paste it into your browser.")
		fmt.Println("Waiting for callback on http://127.0.0.1:7469/callback ...")

		// Launch browser
		if err := browser.OpenURL(authURL); err != nil {
			// Non-fatal: user can open manually
			fmt.Fprintf(os.Stderr, "Warning: could not open browser automatically: %v\n", err)
		}

		// Wait for the OAuth redirect
		code, err := auth.WaitForCallback(ctx, sess)
		if err != nil {
			return fmt.Errorf("OAuth callback failed: %w", err)
		}

		fmt.Println("Authorization code received, exchanging for tokens...")
		tokens, err := auth.ExchangeCode(ctx, sess, code)
		if err != nil {
			return fmt.Errorf("token exchange failed: %w", err)
		}

		// tokens.Sub is the user's DID
		did := tokens.Sub
		if did == "" {
			did = "unknown"
		}

		// Persist to config
		cfg := &config.Config{
			Handle:       handle,
			DID:          did,
			AccessToken:  tokens.AccessToken,
			RefreshToken: tokens.RefreshToken,
			PDSEndpoint:  pdsEndpoint,
		}
		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("failed to save credentials: %w", err)
		}

		fmt.Printf("\n✓ Logged in as %s (%s)\n", handle, did)
		return nil
	},
}

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Remove stored credentials",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil || cfg.Handle == "" {
			fmt.Println("Not currently logged in.")
			return nil
		}
		handle := cfg.Handle
		if err := config.Clear(); err != nil {
			return fmt.Errorf("failed to clear credentials: %w", err)
		}
		fmt.Printf("✓ Logged out %s\n", handle)
		return nil
	},
}

var whoamiCmd = &cobra.Command{
	Use:   "whoami",
	Short: "Show the currently authenticated account",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if cfg.Handle == "" {
			fmt.Println("Not logged in. Run: tangled-cli login")
			return nil
		}
		fmt.Printf("Handle:  %s\n", cfg.Handle)
		fmt.Printf("DID:     %s\n", cfg.DID)
		fmt.Printf("PDS:     %s\n", cfg.PDSEndpoint)
		fmt.Printf("AppView: %s\n", cfg.AppView())
		return nil
	},
}
