package cmd

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/kdubb1337/radarr-cli/internal/config"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

var (
	flagProfileURL    string
	flagProfileAPIKey string
)

var profileCmd = &cobra.Command{
	Use:   "profile",
	Short: "Manage named connection profiles",
	Long: `Manage named connection profiles in ~/.radarr/config.json.

A profile bundles one instance's URL and API key. ` + "`auth add`" + ` creates them;
these subcommands switch between them and edit fields without re-pasting the key.

Precedence when a command runs:
  --profile flag > $RADARR_URL/$RADARR_API_KEY env > active profile > "default".`,
}

var profileSaveCmd = &cobra.Command{
	Use:   "save <name>",
	Short: "Create or update a profile's fields (URL and/or API key)",
	Args:  cobra.ExactArgs(1),
	Example: `  radarr profile save 4k --url http://localhost:8990
  radarr profile save default --api-key <new-key>`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		if flagProfileURL == "" && flagProfileAPIKey == "" {
			return output.Errorf(2, "nothing_to_save", "pass --url and/or --api-key to set")
		}
		f, err := config.Load()
		if err != nil {
			return output.Errorf(1, "config_load", "%v", err)
		}
		p := f.Profiles[name] // zero value if new
		if flagProfileURL != "" {
			p.URL = strings.TrimRight(strings.TrimSpace(flagProfileURL), "/")
		}
		if flagProfileAPIKey != "" {
			p.APIKey = strings.TrimSpace(flagProfileAPIKey)
		}
		config.SetProfile(f, name, p)
		if err := config.Save(f); err != nil {
			return output.Errorf(1, "config_save", "%v", err)
		}
		return output.Emit(map[string]any{
			"saved":   name,
			"url":     p.URL,
			"api_key": config.Redact(p.APIKey),
			"active":  f.Active,
		})
	},
}

var profileUseCmd = &cobra.Command{
	Use:     "use <name>",
	Short:   "Set the active profile",
	Args:    cobra.ExactArgs(1),
	Example: `  radarr profile use 4k`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		f, err := config.Load()
		if err != nil {
			return output.Errorf(1, "config_load", "%v", err)
		}
		if _, ok := f.Profiles[name]; !ok {
			return output.ErrorfEnum(3, "not_found", config.ProfileNames(f),
				"no profile named %q", name)
		}
		f.Active = name
		if err := config.Save(f); err != nil {
			return output.Errorf(1, "config_save", "%v", err)
		}
		return output.Emit(map[string]any{"active": name})
	},
}

var profileGetCmd = &cobra.Command{
	Use:   "get [name]",
	Short: "Show one profile (default: active); API key redacted",
	Args:  cobra.MaximumNArgs(1),
	Example: `  radarr profile get
  radarr profile get 4k --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		f, err := config.Load()
		if err != nil {
			return output.Errorf(1, "config_load", "%v", err)
		}
		// Precedence: positional arg > persistent --profile flag > active.
		name := f.Active
		if flagProfile != "" {
			name = flagProfile
		}
		if len(args) == 1 {
			name = args[0]
		}
		if name == "" {
			return output.ErrorfHint(3, "no_active",
				"add one with: radarr auth add <api-key> --url <base-url>",
				"no active profile")
		}
		p, ok := f.Profiles[name]
		if !ok {
			return output.ErrorfEnum(3, "not_found", config.ProfileNames(f),
				"no profile named %q", name)
		}
		return output.Emit(map[string]any{
			"name":    name,
			"url":     p.URL,
			"api_key": config.Redact(p.APIKey),
			"active":  name == f.Active,
		})
	},
}

var profileListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List saved profiles (API keys redacted)",
	Example: `  radarr profile list --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return emitProfiles()
	},
}

var profileDeleteCmd = &cobra.Command{
	Use:     "delete <name>",
	Short:   "Delete a profile",
	Args:    cobra.ExactArgs(1),
	Example: `  radarr profile delete 4k --force`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return deleteProfile(args[0])
	},
}

func init() {
	profileSaveCmd.Flags().StringVar(&flagProfileURL, "url", "", "Radarr base URL")
	profileSaveCmd.Flags().StringVar(&flagProfileAPIKey, "api-key", "", "API key")

	profileCmd.AddCommand(profileSaveCmd, profileUseCmd, profileGetCmd, profileListCmd, profileDeleteCmd)
	rootCmd.AddCommand(profileCmd)
}
