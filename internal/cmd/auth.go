package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/kdubb1337/radarr-cli/internal/config"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

var (
	flagAuthURL    string
	flagAuthAPIKey string
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Manage Radarr connections (URL + API key)",
	Long: `Manage saved Radarr connections.

A connection ("profile") is one instance's base URL plus its API key. Find the
key in the Radarr web UI under Settings → General → Security → API Key.`,
}

var authAddCmd = &cobra.Command{
	Use:   "add [api-key]",
	Short: "Save a Radarr connection (URL + API key) to a profile",
	Long: `Save a connection to ~/.radarr/config.json (mode 0600).

The API key may be passed as the positional argument, via --api-key, piped on
stdin, or entered at an interactive prompt. --url is always required.`,
	Args: cobra.MaximumNArgs(1),
	Example: `  radarr auth add 0123456789abcdef0123456789abcdef --url http://localhost:7878
  radarr auth add --url http://radarr.local:7878            # prompt for key
  cat key.txt | radarr auth add --url http://localhost:7878
  radarr auth add <key> --url http://localhost:7878 --profile 4k`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if flagAuthURL == "" {
			return output.ErrorfHint(2, "missing_url",
				"pass --url <base-url>, e.g. --url http://localhost:7878",
				"--url is required")
		}

		key, err := resolveAPIKey(args)
		if err != nil {
			return err
		}
		if key == "" {
			return output.Errorf(2, "missing_api_key", "no API key provided")
		}

		name := flagProfile // persistent --profile names the save target
		if name == "" {
			name = "default"
		}

		f, err := config.Load()
		if err != nil {
			return output.Errorf(1, "config_load", "%v", err)
		}
		config.SetProfile(f, name, config.Profile{
			URL:    strings.TrimRight(strings.TrimSpace(flagAuthURL), "/"),
			APIKey: strings.TrimSpace(key),
		})
		if err := config.Save(f); err != nil {
			return output.Errorf(1, "config_save", "%v", err)
		}

		return output.Emit(map[string]any{
			"saved":   name,
			"url":     f.Profiles[name].URL,
			"api_key": config.Redact(f.Profiles[name].APIKey),
			"active":  f.Active,
			"path":    config.Path(),
		})
	},
}

var authListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List saved connections (API keys redacted)",
	Example: `  radarr auth list --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return emitProfiles()
	},
}

var authRemoveCmd = &cobra.Command{
	Use:     "remove [name]",
	Short:   "Delete a saved connection",
	Args:    cobra.MaximumNArgs(1),
	Example: `  radarr auth remove 4k --force`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := "default"
		if len(args) == 1 {
			name = args[0]
		}
		return deleteProfile(name)
	},
}

// resolveAPIKey gets the key from arg > --api-key > stdin pipe > interactive prompt.
func resolveAPIKey(args []string) (string, error) {
	if len(args) == 1 && args[0] != "" {
		return args[0], nil
	}
	if flagAuthAPIKey != "" {
		return flagAuthAPIKey, nil
	}
	// Piped stdin (e.g. from a secret manager).
	if !isatty.IsTerminal(os.Stdin.Fd()) {
		b, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if s := strings.TrimSpace(b); s != "" {
			return s, nil
		}
	}
	// Interactive prompt, unless suppressed.
	if flagNoInput {
		return "", output.Errorf(2, "no_api_key",
			"--no-input set and no API key supplied (arg, --api-key, or stdin)")
	}
	if isatty.IsTerminal(os.Stdin.Fd()) {
		fmt.Fprint(os.Stderr, "Radarr API key: ")
		b, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		return strings.TrimSpace(b), nil
	}
	return "", nil
}

// emitProfiles is shared by `auth list` and `profile list`.
func emitProfiles() error {
	f, err := config.Load()
	if err != nil {
		return output.Errorf(1, "config_load", "%v", err)
	}
	type row struct {
		Name   string `json:"name"`
		URL    string `json:"url"`
		APIKey string `json:"api_key"`
		Active bool   `json:"active"`
	}
	rows := make([]row, 0, len(f.Profiles))
	for _, name := range config.ProfileNames(f) {
		p := f.Profiles[name]
		rows = append(rows, row{
			Name:   name,
			URL:    p.URL,
			APIKey: config.Redact(p.APIKey),
			Active: name == f.Active,
		})
	}
	if len(rows) == 0 {
		return output.Emit(map[string]any{
			"profiles": []any{},
			"hint":     "no connections saved; add one with: radarr auth add <api-key> --url <base-url>",
		})
	}
	return output.Emit(rows)
}

// deleteProfile is shared by `auth remove` and `profile delete`.
func deleteProfile(name string) error {
	if !flagForce && !flagYes {
		return output.ErrorfHint(2, "needs_force",
			"re-run with --force to confirm deletion",
			"deleting profile %q requires --force", name)
	}
	f, err := config.Load()
	if err != nil {
		return output.Errorf(1, "config_load", "%v", err)
	}
	if !config.DeleteProfile(f, name) {
		return output.Errorf(3, "not_found", "no profile named %q", name)
	}
	if err := config.Save(f); err != nil {
		return output.Errorf(1, "config_save", "%v", err)
	}
	return output.Emit(map[string]any{
		"removed": name,
		"active":  f.Active,
	})
}

func init() {
	authAddCmd.Flags().StringVar(&flagAuthURL, "url", "", "Radarr base URL (e.g. http://localhost:7878)")
	authAddCmd.Flags().StringVar(&flagAuthAPIKey, "api-key", "", "API key (overrides positional arg; or pipe via stdin)")

	authCmd.AddCommand(authAddCmd, authListCmd, authRemoveCmd)
	rootCmd.AddCommand(authCmd)
}
