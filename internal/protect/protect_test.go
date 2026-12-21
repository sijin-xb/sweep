package protect

import (
	"os"
	"path/filepath"
	"testing"
)

func withHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func TestProtectedDirs(t *testing.T) {
	home := withHome(t)
	for _, rel := range []string{".ssh", ".gnupg", ".aws", ".config/gh", ".local/share/keyrings"} {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := Check(p); err == nil {
			t.Fatalf("%s should be protected", rel)
		}
		if err := Check(filepath.Join(p, "nested", "file")); err == nil {
			t.Fatalf("%s/nested should be protected", rel)
		}
	}
}

func TestNormalPathAllowed(t *testing.T) {
	home := withHome(t)
	p := filepath.Join(home, "dev", "proj", "target")
	if err := Check(p); err != nil {
		t.Fatalf("expected allowed, got %v", err)
	}
}

func TestOutsideHomeProtected(t *testing.T) {
	withHome(t)
	if err := Check("/etc/passwd"); err == nil {
		t.Fatal("path outside home should be refused")
	}
}

func TestSystemAllowedPath(t *testing.T) {
	withHome(t)
	if err := Check("/var/cache/pacman/pkg"); err != nil {
		t.Fatalf("pacman cache should be allowed: %v", err)
	}
	if err := Check("/var/cache/pacman/pkg/foo.pkg.tar.zst"); err != nil {
		t.Fatalf("pacman cache child should be allowed: %v", err)
	}
	if err := Check("/var/cache/pacman"); err == nil {
		t.Fatal("parent of pacman cache must stay refused")
	}
	if err := Check("/var/cache/other"); err == nil {
		t.Fatal("unrelated system cache must stay refused")
	}
}
