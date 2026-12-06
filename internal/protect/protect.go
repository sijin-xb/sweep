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
		return true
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
