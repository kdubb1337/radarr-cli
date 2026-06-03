package cmd

import (
	"github.com/spf13/cobra"

	"github.com/kdubb1337/radarr-cli/internal/api"
	"github.com/kdubb1337/radarr-cli/internal/config"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

var doctorCmd = &cobra.Command{
	Use:     "doctor",
	Short:   "Health check: profile, credentials, and live API reachability",
	Example: `  radarr doctor --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		type check struct {
			Name   string `json:"name"`
			Status string `json:"status"` // ok | warn | missing | error
			Detail string `json:"detail,omitempty"`
		}
		r := config.Active()

		checks := []check{
			{Name: "config_path", Status: "ok", Detail: config.Path()},
		}

		profileStatus := "ok"
		profileDetail := r.Name
		if r.Name == "" {
			profileStatus = "warn"
			profileDetail = "no saved profile; using env vars / flags only"
		}
		checks = append(checks, check{Name: "profile", Status: profileStatus, Detail: profileDetail})

		urlCheck := check{Name: "url", Status: "ok", Detail: r.Profile.URL}
		if r.Profile.URL == "" {
			urlCheck.Status, urlCheck.Detail = "missing", "set RADARR_URL or run: radarr auth add <api-key> --url <base-url>"
		} else if r.URLSource != "" {
			urlCheck.Detail = r.Profile.URL + "  (" + r.URLSource + ")"
		}
		checks = append(checks, urlCheck)

		keyCheck := check{Name: "api_key", Status: "ok", Detail: config.Redact(r.Profile.APIKey)}
		if r.Profile.APIKey == "" {
			keyCheck.Status, keyCheck.Detail = "missing", "set RADARR_API_KEY or run: radarr auth add <api-key> --url <base-url>"
		} else if r.APIKeySource != "" {
			keyCheck.Detail = config.Redact(r.Profile.APIKey) + "  (" + r.APIKeySource + ")"
		}
		checks = append(checks, keyCheck)

		ok := true
		apiCheck := check{Name: "api_reachable"}
		if r.Profile.URL == "" || r.Profile.APIKey == "" {
			apiCheck.Status, apiCheck.Detail = "skipped", "credentials incomplete"
			ok = false
		} else {
			client, err := api.New()
			if err != nil {
				apiCheck.Status, apiCheck.Detail = "error", err.Error()
				ok = false
			} else if st, err := client.SystemStatus(cmd.Context()); err != nil {
				apiCheck.Status, apiCheck.Detail = "error", err.Error()
				ok = false
			} else {
				apiCheck.Status = "ok"
				apiCheck.Detail = label(st)
			}
		}
		checks = append(checks, apiCheck)

		report := map[string]any{"ok": ok, "checks": checks}
		if !ok {
			// Non-zero exit so agents can branch on `doctor` failing in scripts.
			_ = output.Emit(report)
			return &silentExit{code: 4}
		}
		return output.Emit(report)
	},
}

func label(st *api.SystemStatus) string {
	name := st.InstanceName
	if name == "" {
		name = st.AppName
	}
	if name == "" {
		name = "Radarr"
	}
	if st.Version != "" {
		return name + " v" + st.Version
	}
	return name
}

// silentExit carries an exit code without printing another error envelope
// (doctor already emitted its structured report to stdout).
type silentExit struct{ code int }

func (e *silentExit) Error() string { return "" }
func (e *silentExit) ExitCode() int { return e.code }

func init() {
	rootCmd.AddCommand(doctorCmd)
}
