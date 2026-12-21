package pkgcache

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseDryRun(t *testing.T) {
	out := "\n==> finished dry run: 69 candidates (disk space saved: 800.84 MiB)\n"
	p, ok := parseDryRun(out)
	if !ok {
		t.Fatal("expected parse ok")
	}
	if p.Candidates != 69 {
		t.Fatalf("candidates = %d, want 69", p.Candidates)
	}
	if p.Bytes < 800*1024*1024 || p.Bytes > 801*1024*1024 {
		t.Fatalf("bytes = %d, want ~800.84 MiB", p.Bytes)
	}
}

func TestParseDryRunNoCandidates(t *testing.T) {
	if _, ok := parseDryRun("==> no candidate packages found for pruning\n"); ok {
		t.Fatal("no-candidate output must not parse as a plan")
	}
}

func TestAurItemsSkipsInstalled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	clone := filepath.Join(home, ".cache", "paru", "clone")
	for _, d := range []string{"installed-pkg", "orphan-pkg"} {
		p := filepath.Join(clone, d)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "PKGBUILD"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := installedPackages
	installedPackages = func() map[string]bool { return map[string]bool{"installed-pkg": true} }
	defer func() { installedPackages = old }()

	items := AurItems()
	if len(items) != 1 {
		t.Fatalf("expected 1 AUR item, got %d: %+v", len(items), items)
	}
	if filepath.Base(items[0].Path) != "orphan-pkg" {
		t.Fatalf("unexpected item: %s", items[0].Path)
	}
	if items[0].Category != "aur-build-cache" || items[0].Action != "remove" {
		t.Fatalf("unexpected item: %+v", items[0])
	}
}
