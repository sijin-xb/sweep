package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sijin-xb/sweep/internal/config"
)

func setup(t *testing.T) (string, config.Config) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cfg := config.Default()
	cfg.Categories.PackageCache = nil
	cfg.Categories.LanguageCache = nil
	cfg.Categories.EditorCache = nil
	cfg.Categories.OldVersions = nil
	return home, cfg
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestNestedBuildDirListedOnce(t *testing.T) {
	home, cfg := setup(t)
	proj := filepath.Join(home, "dev", "p")
	mkdir(t, filepath.Join(proj, "target", "debug", "build"))
	if err := os.WriteFile(filepath.Join(proj, "target", "debug", "build", "x"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := ScanWith(cfg, Options{MaxDepth: 8})
	var targets []string
	for _, it := range res.Items {
		if filepath.Base(it.Path) == "target" || filepath.Base(it.Path) == "build" {
			targets = append(targets, it.Path)
		}
	}
	if len(targets) != 1 {
		t.Fatalf("expected exactly one build dir, got %v", targets)
	}
	if filepath.Base(targets[0]) != "target" {
		t.Fatalf("expected parent target, got %s", targets[0])
	}
}

func TestProtectedBuildDirSkipped(t *testing.T) {
	home, cfg := setup(t)
	mkdir(t, filepath.Join(home, ".config", "Code", "User", "build"))
	res := ScanWith(cfg, Options{MaxDepth: 8})
	for _, it := range res.Items {
		if filepath.Base(it.Path) == "build" {
			t.Fatalf("protected build dir leaked into scan: %s", it.Path)
		}
	}
}

func TestWhitelistRespected(t *testing.T) {
	home, cfg := setup(t)
	keep := filepath.Join(home, "dev", "keepme")
	mkdir(t, filepath.Join(keep, "target"))
	cfg.Whitelist = []string{keep}
	res := ScanWith(cfg, Options{MaxDepth: 8})
	for _, it := range res.Items {
		if it.Path == filepath.Join(keep, "target") {
			t.Fatal("whitelisted path should be skipped")
		}
	}
}

func TestOldVersionsMarkedReview(t *testing.T) {
	home, cfg := setup(t)
	old := filepath.Join(home, ".gradle-dists")
	mkdir(t, old)
	if err := os.WriteFile(filepath.Join(old, "a.zip"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.Categories.OldVersions = []string{old}
	res := ScanWith(cfg, Options{MaxDepth: 8})
	found := false
	for _, it := range res.Items {
		if it.Category == "old-versions" {
			found = true
			if it.Action != "review" {
				t.Fatalf("old versions must be review, got %s", it.Action)
			}
		}
	}
	if !found {
		t.Fatal("expected old-versions item")
	}
}

func TestMaxDepthTruncates(t *testing.T) {
	home, cfg := setup(t)
	proj := filepath.Join(home, "dev", "deep")
	deep := filepath.Join(proj, "a", "b", "c", "d", "e", "target")
	mkdir(t, deep)
	if err := os.WriteFile(filepath.Join(deep, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := ScanWith(cfg, Options{MaxDepth: 2})
	for _, it := range res.Items {
		if it.Path == deep {
			t.Fatal("build dir below max depth must not be listed")
		}
	}
	if len(res.Truncated) == 0 {
		t.Fatal("expected truncation warning")
	}
}

func TestMaxDepthAllowsShallow(t *testing.T) {
	home, cfg := setup(t)
	proj := filepath.Join(home, "dev", "shallow")
	shallow := filepath.Join(proj, "target")
	mkdir(t, shallow)
	if err := os.WriteFile(filepath.Join(shallow, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := ScanWith(cfg, Options{MaxDepth: 8})
	found := false
	for _, it := range res.Items {
		if it.Path == shallow {
			found = true
		}
	}
	if !found {
		t.Fatal("shallow build dir should be listed")
	}
	if len(res.Truncated) != 0 {
		t.Fatalf("unexpected truncation: %v", res.Truncated)
	}
}
