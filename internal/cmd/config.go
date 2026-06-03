package cmd

import (
	"sort"

	"github.com/spf13/cobra"

	"github.com/kdubb1337/radarr-cli/internal/config"
	"github.com/kdubb1337/radarr-cli/internal/output"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "View and set per-profile defaults (e.g. default quality profile)",
	Long: `Store add-time defaults on the active profile so 'movie add' doesn't need
--quality-profile / --root-folder every time.

Keys:
  default-quality-profile       id or name, e.g. HD-1080p
  default-root-folder           path or id, e.g. /movies
  default-minimum-availability  announced | inCinemas | released`,
}

// configKeys maps a user-facing kebab key to a getter/setter on a Profile.
var configKeys = map[string]struct {
	get func(config.Profile) string
	set func(*config.Profile, string)
}{
	"default-quality-profile": {
		func(p config.Profile) string { return p.DefaultQualityProfile },
		func(p *config.Profile, v string) { p.DefaultQualityProfile = v },
	},
	"default-root-folder": {
		func(p config.Profile) string { return p.DefaultRootFolder },
		func(p *config.Profile, v string) { p.DefaultRootFolder = v },
	},
	"default-minimum-availability": {
		func(p config.Profile) string { return p.DefaultMinimumAvailability },
		func(p *config.Profile, v string) { p.DefaultMinimumAvailability = v },
	},
}

func configKeyNames() []string {
	names := make([]string, 0, len(configKeys))
	for k := range configKeys {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// targetProfile returns the config file + the profile name config commands write
// to (the resolved active profile), erroring if there is no saved profile yet.
func targetProfile() (*config.File, string, error) {
	f, err := config.Load()
	if err != nil {
		return nil, "", output.Errorf(1, "config_read", "%v", err)
	}
	name := config.Active().Name
	if name == "" {
		return nil, "", output.ErrorfHint(4, "no_profile",
			"run: radarr auth add <api-key> --url <base-url>",
			"no saved profile to configure")
	}
	if _, ok := f.Profiles[name]; !ok {
		return nil, "", output.ErrorfHint(4, "no_profile",
			"run: radarr auth add <api-key> --url <base-url>",
			"profile %q is not saved in %s", name, config.Path())
	}
	return f, name, nil
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a profile default",
	Args:  cobra.ExactArgs(2),
	Example: `  radarr config set default-quality-profile HD-1080p
  radarr config set default-root-folder /movies`,
	RunE: func(cmd *cobra.Command, args []string) error {
		key, val := args[0], args[1]
		kc, ok := configKeys[key]
		if !ok {
			return output.ErrorfEnum(2, "bad_config_key", configKeyNames(), "unknown config key %q", key)
		}
		f, name, err := targetProfile()
		if err != nil {
			return err
		}
		p := f.Profiles[name]
		kc.set(&p, val)
		f.Profiles[name] = p
		if err := config.Save(f); err != nil {
			return output.Errorf(1, "config_write", "%v", err)
		}
		return output.Emit(map[string]any{"profile": name, "key": key, "value": val})
	},
}

var configUnsetCmd = &cobra.Command{
	Use:     "unset <key>",
	Short:   "Clear a profile default",
	Args:    cobra.ExactArgs(1),
	Example: `  radarr config unset default-quality-profile`,
	RunE: func(cmd *cobra.Command, args []string) error {
		key := args[0]
		kc, ok := configKeys[key]
		if !ok {
			return output.ErrorfEnum(2, "bad_config_key", configKeyNames(), "unknown config key %q", key)
		}
		f, name, err := targetProfile()
		if err != nil {
			return err
		}
		p := f.Profiles[name]
		kc.set(&p, "")
		f.Profiles[name] = p
		if err := config.Save(f); err != nil {
			return output.Errorf(1, "config_write", "%v", err)
		}
		return output.Emit(map[string]any{"profile": name, "key": key, "value": ""})
	},
}

var configGetCmd = &cobra.Command{
	Use:     "get [key]",
	Short:   "Show profile defaults (all keys, or one)",
	Args:    cobra.MaximumNArgs(1),
	Example: `  radarr config get`,
	RunE: func(cmd *cobra.Command, args []string) error {
		f, name, err := targetProfile()
		if err != nil {
			return err
		}
		p := f.Profiles[name]
		if len(args) == 1 {
			kc, ok := configKeys[args[0]]
			if !ok {
				return output.ErrorfEnum(2, "bad_config_key", configKeyNames(), "unknown config key %q", args[0])
			}
			return output.Emit(map[string]any{"profile": name, "key": args[0], "value": kc.get(p)})
		}
		out := map[string]any{"profile": name}
		for _, k := range configKeyNames() {
			out[k] = configKeys[k].get(p)
		}
		return output.Emit(out)
	},
}

func init() {
	configCmd.AddCommand(configSetCmd, configGetCmd, configUnsetCmd)
	rootCmd.AddCommand(configCmd)
}
