package cmd

import (
	"github.com/spf13/cobra"

	"github.com/kdubb1337/radarr-cli/internal/output"
)

// --- quality profiles -------------------------------------------------------

var qualityProfileCmd = &cobra.Command{
	Use:     "qualityprofile",
	Short:   "Quality profiles (needed when adding a movie)",
	Aliases: []string{"quality-profile"},
}

var qualityProfileListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List quality profiles (id + name)",
	Example: `  radarr qualityprofile list --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newClient()
		if err != nil {
			return err
		}
		profiles, err := client.QualityProfiles(cmd.Context())
		if err != nil {
			return err
		}
		return output.Emit(profiles)
	},
}

// --- root folders -----------------------------------------------------------

var rootFolderCmd = &cobra.Command{
	Use:     "rootfolder",
	Short:   "Library root folders (needed when adding a movie)",
	Aliases: []string{"root-folder"},
}

var rootFolderListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List root folders (id, path, free space)",
	Example: `  radarr rootfolder list --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newClient()
		if err != nil {
			return err
		}
		folders, err := client.RootFolders(cmd.Context())
		if err != nil {
			return err
		}
		rows := make([]map[string]any, len(folders))
		for i, f := range folders {
			rows[i] = map[string]any{
				"id":            f.ID,
				"path":          f.Path,
				"accessible":    f.Accessible,
				"free_space_gb": roundGB(f.FreeSpace),
			}
		}
		return output.Emit(rows)
	},
}

// --- queue ------------------------------------------------------------------

var flagQueuePageSize int

var queueCmd = &cobra.Command{
	Use:   "queue",
	Short: "Inspect the active download queue",
}

var queueListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List items currently downloading or pending",
	Example: `  radarr queue list --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := newClient()
		if err != nil {
			return err
		}
		q, err := client.Queue(cmd.Context(), flagQueuePageSize)
		if err != nil {
			return err
		}
		return output.Emit(q)
	},
}

func init() {
	queueListCmd.Flags().IntVar(&flagQueuePageSize, "limit", 50, "max queue items to return")

	qualityProfileCmd.AddCommand(qualityProfileListCmd)
	rootFolderCmd.AddCommand(rootFolderListCmd)
	queueCmd.AddCommand(queueListCmd)
	rootCmd.AddCommand(qualityProfileCmd, rootFolderCmd, queueCmd)
}
