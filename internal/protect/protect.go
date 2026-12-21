package protect

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var Protected = []string{
	".ssh",
	".gnupg",
	".aws",
	".kube",
	".password-store",
	".pki",
	".netrc",
	".pgpass",
	".thunderbird",
	".mozilla",
	".wallet",
	".electrum",
	".bitcoin",
	".ethereum",
	".config/gh",
	".config/git",
	".config/mozilla",
	".config/google-chrome",
	".config/chromium",
	".config/zen",
	".config/BraveSoftware",
	".config/vivaldi",
	".config/opera",
	".config/Code/User",
	".config/Code - OSS/User",
	".config/Cursor/User",
	".config/Bitwarden",
	".config/keepassxc",
	".config/1Password",
	".config/Signal",
	".config/Throne",
	".config/QQ",
	".local/share/keyrings",
	".local/share/1Password",
	".docker/config.json",
}

// SystemAllowed lists absolute paths outside the home directory that sweep is
// allowed to manage. They are package manager caches rebuilt on demand, so
// they never contain user data. Everything else outside home stays refused.
var SystemAllowed = []string{
	"/var/cache/pacman/pkg",
	"/var/cache/paru",
	"/var/cache/pikaur",
	"/var/cache/yay",
}

func IsSystemAllowed(path string) bool {
	p := filepath.Clean(path)
	for _, a := range SystemAllowed {
		if p == a || strings.HasPrefix(p, a+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func Home() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "/"
}

func IsProtected(path string) bool {
	home := Home()
	rel, err := filepath.Rel(home, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return !IsSystemAllowed(path)
	}
	if IsSystemAllowed(path) {
		return false
	}
	for _, p := range Protected {
		if rel == p || strings.HasPrefix(rel, p+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func Check(path string) error {
	if IsProtected(path) {
		return fmt.Errorf("protected path: %s", path)
	}
	return nil
}
