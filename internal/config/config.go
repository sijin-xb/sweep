package config

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/sijin-xb/sweep/internal/protect"
)

type Categories struct {
	PackageCache   []string `toml:"package_cache"`
	LanguageCache  []string `toml:"language_cache"`
	EditorCache    []string `toml:"editor_cache"`
	BuildArtifacts []string `toml:"build_artifacts"`
	OldVersions    []string `toml:"old_versions"`
}

type Config struct {
	Trash          bool       `toml:"trash"`
	MinFileSizeMB  uint64     `toml:"min_file_size_mb"`
	OlderThanDays  uint64     `toml:"older_than_days"`
	DevRoots       []string   `toml:"dev_roots"`
	Whitelist      []string   `toml:"whitelist"`
	ExtraProtected []string   `toml:"extra_protected"`
	Categories     Categories `toml:"categories"`
}

func Default() Config {
	return Config{
		Trash:         true,
		MinFileSizeMB: 10,
		OlderThanDays: 90,
		DevRoots:      []string{"~/dev", "~/code", "~/src", "~/projects", "~/workspace"},
		Categories: Categories{
			PackageCache: []string{
				"~/.cache/paru",
				"~/.cache/yay",
				"~/.cache/pikaur",
				"~/.cache/apt",
				"~/.cache/dnf",
				"~/.cache/zypper",
			},
			LanguageCache: []string{
				"~/.cache/go-build",
				"~/.npm/_npx",
				"~/.npm/_prebuilds",
				"~/.cache/uv",
				"~/.cache/pip",
				"~/.cache/pypoetry",
				"~/.cache/composer",
				"~/.cache/bundle",
				"~/.cache/deno",
			},
			EditorCache: []string{
				"~/.cache/google-chrome",
				"~/.cache/chromium",
				"~/.cache/mozilla",
				"~/.cache/tracker3",
				"~/.cache/thumbnails",
				"~/.cache/fontconfig",
				"~/.cache/JetBrains",
				"~/.config/Code/CachedData",
				"~/.config/Code/CachedExtensionVSIXs",
				"~/.config/Cursor/CachedData",
			},
			BuildArtifacts: []string{
				"target",
				"node_modules",
				"dist",
				"build",
				".venv",
				"__pycache__",
				".next",
				".turbo",
				".pytest_cache",
				".mypy_cache",
				".gradle",
				".cxx",
				".kotlin",
				".dart_tool",
			},
			OldVersions: []string{
				"~/.gradle/wrapper/dists",
				"~/.sdkman/archives",
				"~/.nvm/.cache",
				"~/.rustup/downloads",
			},
		},
	}
}

func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(protect.Home(), ".config")
	}
	return filepath.Join(dir, "sweep", "config.toml")
}

func Load() (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(Path())
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	loaded := Default()
	if err := toml.Unmarshal(data, &loaded); err != nil {
		return cfg, err
	}
	return loaded, nil
}

func (c Config) Expand(raw string) string {
	if strings.HasPrefix(raw, "~/") {
		return filepath.Join(protect.Home(), raw[2:])
	}
	return raw
}

func (c Config) ExpandDevRoots() []string {
	var out []string
	for _, raw := range c.DevRoots {
		p := c.Expand(raw)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

func (c Config) IsWhitelisted(path string) bool {
	path = filepath.Clean(path)
	for _, w := range c.Whitelist {
		e := filepath.Clean(c.Expand(w))
		if path == e || strings.HasPrefix(path, e+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (c Config) IsExtraProtected(path string) bool {
	path = filepath.Clean(path)
	for _, w := range c.ExtraProtected {
		e := filepath.Clean(c.Expand(w))
		if path == e || strings.HasPrefix(path, e+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

type Item struct {
	Category string `json:"category"`
	Path     string `json:"path"`
	Bytes    uint64 `json:"bytes"`
	Risk     string `json:"risk"`
	Action   string `json:"action"`
	Note     string `json:"note"`
}
