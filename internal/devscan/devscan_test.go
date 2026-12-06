package devscan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sijin-xb/sweep/internal/config"
)

func setup(t *testing.T) (string, config.Config) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg := config.Default()
	cfg.Categories.BuildArtifacts = []string{"target", "node_modules"}
	return home, cfg
}

func TestFindsBuildDirs(t *testing.T) {
	home, cfg := setup(t)
	root := filepath.Join(home, "dev")
	for _, p := range []string{"a/target", "b/node_modules", "c/src"} {
		if err := os.MkdirAll(filepath.Join(root, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	found := Scan(cfg, Options{Root: root})
	if len(found) != 2 {
		t.Fatalf("expected 2 build dirs, got %d", len(found))
	}
}

func TestOlderThanFilter(t *testing.T) {
	home, cfg := setup(t)
	root := filepath.Join(home, "dev")
	oldDir := filepath.Join(root, "old", "target")
	newDir := filepath.Join(root, "new", "target")
	for _, d := range []string{oldDir, newDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "f"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-100 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(oldDir, "f"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(oldDir, old, old); err != nil {
		t.Fatal(err)
	}
	found := Scan(cfg, Options{Root: root, OlderThan: 90 * 24 * time.Hour, HasOlderThan: true})
	if len(found) != 1 {
		t.Fatalf("expected 1 old build dir, got %d", len(found))
	}
	if found[0].Path != oldDir {
		t.Fatalf("wrong dir: %s", found[0].Path)
	}
}

func TestParseAge(t *testing.T) {
	cases := map[string]time.Duration{
		"1d": 24 * time.Hour,
		"2w": 14 * 24 * time.Hour,
		"6m": 180 * 24 * time.Hour,
		"1y": 365 * 24 * time.Hour,
	}
	for in, want := range cases {
		got, err := ParseAge(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got != want {
			t.Fatalf("%s: want %v got %v", in, want, got)
		}
	}
	if _, err := ParseAge("90"); err == nil {
		t.Fatal("missing unit must error")
	}
	if _, err := ParseAge("90x"); err == nil {
		t.Fatal("bad unit must error")
	}
}

func TestMaxDepthTruncates(t *testing.T) {
	home, cfg := setup(t)
	root := filepath.Join(home, "dev")
	deep := filepath.Join(root, "p", "a", "b", "c", "d", "e", "target")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	res := ScanWith(cfg, Options{Root: root, MaxDepth: 2})
	for _, f := range res.Found {
		if f.Path == deep {
			t.Fatal("build dir below max depth must not be listed")
		}
	}
	if len(res.Truncated) == 0 {
		t.Fatal("expected truncation warning")
	}
}

func TestMaxDepthAllowsShallow(t *testing.T) {
	home, cfg := setup(t)
	root := filepath.Join(home, "dev")
	shallow := filepath.Join(root, "p", "target")
	if err := os.MkdirAll(shallow, 0o755); err != nil {
		t.Fatal(err)
	}
	res := ScanWith(cfg, Options{Root: root, MaxDepth: 8})
	found := false
	for _, f := range res.Found {
		if f.Path == shallow {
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
