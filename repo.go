package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/edelmanja/tangled-cli/internal/api"
	"github.com/edelmanja/tangled-cli/internal/config"
	"github.com/spf13/cobra"
)

var repoCmd = &cobra.Command{
	Use:   "repo",
	Short: "Manage Tangled repositories",
	Long:  `Create, list, rename, and delete repositories on Tangled.`,
}

func init() {
	// repo create
	repoCreateCmd.Flags().StringP("description", "d", "", "Repository description")
	repoCreateCmd.Flags().BoolP("private", "p", false, "Make repository private")
	repoCreateCmd.Flags().StringP("knot", "k", "", "Knot hostname to host on (default: tangled.org)")
	repoCreateCmd.Flags().Bool("no-init", false, "Skip creating initial commit with README")
	repoCreateCmd.Flags().Bool("no-clone", false, "Don't clone the repo locally after creation")

	// repo list
	repoListCmd.Flags().StringP("user", "u", "", "List repos for a different user (default: yourself)")

	// repo delete
	repoDeleteCmd.Flags().Bool("yes", false, "Skip confirmation prompt")

	repoCmd.AddCommand(repoCreateCmd)
	repoCmd.AddCommand(repoListCmd)
	repoCmd.AddCommand(repoDeleteCmd)
	repoCmd.AddCommand(repoRenameCmd)
}

// requireAuth loads the config and verifies the user is logged in.
// Returns the config and an API client.
func requireAuth() (*config.Config, *api.Client, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, fmt.Errorf("could not load config: %w", err)
	}
	if cfg.Handle == "" || cfg.AccessToken == "" {
		return nil, nil, fmt.Errorf("not logged in — run: tangled-cli login")
	}
	client := api.New(cfg.AppView(), cfg.AccessToken, cfg.Handle)
	return cfg, client, nil
}

// ===== repo create =====

var repoCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a new repository on Tangled",
	Long: `Create a new Tangled repository and optionally clone it locally.

By default, the repo will be created on tangled.org's managed knot and
a git remote will be set up in the current directory if --no-clone is not set.`,
	Example: `  tangled-cli repo create my-project
  tangled-cli repo create my-project -d "A cool project" --private
  tangled-cli repo create my-project --knot custom-knot.example.com`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		name := args[0]

		cfg, client, err := requireAuth()
		if err != nil {
			return err
		}

		desc, _ := cmd.Flags().GetString("description")
		private, _ := cmd.Flags().GetBool("private")
		knot, _ := cmd.Flags().GetString("knot")
		noInit, _ := cmd.Flags().GetBool("no-init")

		fmt.Printf("Creating repository %s/%s...\n", cfg.Handle, name)

		req := api.CreateRepoRequest{
			Name:        name,
			Description: desc,
			Private:     private,
			Knot:        knot,
			Init:        !noInit,
		}

		repo, err := client.CreateRepo(ctx, req)
		if err != nil {
			return fmt.Errorf("failed to create repo: %w", err)
		}

		// Print success and next steps
		knotHost := knot
		if knotHost == "" {
			knotHost = "tangled.org"
		}

		sshRemote := fmt.Sprintf("git@%s:%s/%s", knotHost, cfg.Handle, name)
		httpsRemote := fmt.Sprintf("https://%s/%s/%s", knotHost, cfg.Handle, name)

		fmt.Printf("\n✓ Repository created: %s\n", name)
		if repo.Description != "" {
			fmt.Printf("  Description: %s\n", repo.Description)
		}
		if repo.Private {
			fmt.Printf("  Visibility:  private\n")
		}
		fmt.Printf("  Knot:        %s\n", knotHost)
		fmt.Printf("\nSSH remote:   %s\n", sshRemote)
		fmt.Printf("HTTPS remote: %s\n", httpsRemote)
		fmt.Printf("\nTo clone:     git clone %s\n", sshRemote)
		fmt.Printf("To add remote to existing repo:\n")
		fmt.Printf("  git remote add origin %s\n", sshRemote)

		return nil
	},
}

// ===== repo list =====

var repoListCmd = &cobra.Command{
	Use:   "list",
	Short: "List repositories",
	Example: `  tangled-cli repo list
  tangled-cli repo list --user someone.bsky.social`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		cfg, client, err := requireAuth()
		if err != nil {
			return err
		}

		handle, _ := cmd.Flags().GetString("user")
		if handle == "" {
			handle = cfg.Handle
		}

		repos, err := client.ListRepos(ctx, handle)
		if err != nil {
			return fmt.Errorf("failed to list repos: %w", err)
		}

		if len(repos) == 0 {
			fmt.Printf("No repositories found for %s\n", handle)
			return nil
		}

		fmt.Printf("Repositories for %s:\n\n", handle)
		for _, r := range repos {
			visibility := "public"
			if r.Private {
				visibility = "private"
			}
			knot := r.Knot
			if knot == "" {
				knot = "tangled.org"
			}
			stars := ""
			if r.Stars > 0 {
				stars = fmt.Sprintf(" ★ %d", r.Stars)
			}
			fmt.Printf("  %-30s  [%s] %s%s\n", r.Name, visibility, r.Description, stars)
			fmt.Printf("  %-30s  git@%s:%s/%s\n", "", knot, handle, r.Name)
			fmt.Println()
		}
		return nil
	},
}

// ===== repo delete =====

var repoDeleteCmd = &cobra.Command{
	Use:   "delete <name>",
	Short: "Delete a repository",
	Long:  `Permanently delete a repository. This action cannot be undone.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		name := args[0]

		cfg, client, err := requireAuth()
		if err != nil {
			return err
		}

		skipConfirm, _ := cmd.Flags().GetBool("yes")
		if !skipConfirm {
			fmt.Printf("Delete %s/%s? This cannot be undone. Type the repo name to confirm: ", cfg.Handle, name)
			var confirm string
			fmt.Scanln(&confirm)
			if strings.TrimSpace(confirm) != name {
				fmt.Println("Aborted.")
				return nil
			}
		}

		fmt.Printf("Deleting %s/%s...\n", cfg.Handle, name)
		if err := client.DeleteRepo(ctx, cfg.Handle, name); err != nil {
			return fmt.Errorf("failed to delete repo: %w", err)
		}

		fmt.Printf("✓ Deleted %s/%s\n", cfg.Handle, name)
		return nil
	},
}

// ===== repo rename =====

var repoRenameCmd = &cobra.Command{
	Use:   "rename <old-name> <new-name>",
	Short: "Rename a repository",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		oldName, newName := args[0], args[1]

		cfg, client, err := requireAuth()
		if err != nil {
			return err
		}

		fmt.Printf("Renaming %s/%s → %s...\n", cfg.Handle, oldName, newName)
		if err := client.RenameRepo(ctx, cfg.Handle, oldName, newName); err != nil {
			return fmt.Errorf("failed to rename repo: %w", err)
		}

		fmt.Printf("✓ Renamed to %s/%s\n", cfg.Handle, newName)
		fmt.Printf("  Update your remote: git remote set-url origin git@tangled.org:%s/%s\n",
			cfg.Handle, newName)
		return nil
	},
}
