package dupes

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sijin-xb/sweep/internal/output"
)

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func setMtime(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestFindsDuplicates(t *testing.T) {
	root := t.TempDir()
	big := make([]byte, 32*1024)
	write(t, filepath.Join(root, "a", "one.bin"), big)
	write(t, filepath.Join(root, "b", "two.bin"), big)
	write(t, filepath.Join(root, "c", "other.bin"), []byte("different"))
	groups := Find(Options{Root: root, MinBytes: 1024})
	if len(groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(groups))
	}
	if len(groups[0].Files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(groups[0].Files))
	}
}

func TestRespectsMinSize(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a.bin"), []byte("same"))
	write(t, filepath.Join(root, "b.bin"), []byte("same"))
	groups := Find(Options{Root: root, MinBytes: 1024})
	if len(groups) != 0 {
		t.Fatalf("expected no groups below min size, got %d", len(groups))
	}
}

func TestHardlinksIgnored(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "a.bin")
	write(t, src, make([]byte, 32*1024))
	link := filepath.Join(root, "b.bin")
	if err := os.Link(src, link); err != nil {
		t.Skip("hardlinks unsupported")
	}
	groups := Find(Options{Root: root, MinBytes: 1024})
	if len(groups) != 0 {
		t.Fatalf("hardlinked files must not be reported as duplicates, got %d", len(groups))
	}
}

func TestParseKeep(t *testing.T) {
	for _, in := range []string{"oldest", "newest", "shortest-path"} {
		if _, err := ParseKeep(in); err != nil {
			t.Fatalf("%s: %v", in, err)
		}
	}
	for _, in := range []string{"", "foo", "OLDEST"} {
		if _, err := ParseKeep(in); err == nil {
			t.Fatalf("%q should be rejected", in)
		}
	}
}

func TestChooseKeeperOldest(t *testing.T) {
	now := time.Now()
	files := []FileInfo{
		{Path: "/a/x", ModTime: now.UnixNano()},
		{Path: "/b/x", ModTime: now.Add(-time.Hour).UnixNano()},
		{Path: "/c/x", ModTime: now.Add(-time.Minute).UnixNano()},
	}
	idx, ok := ChooseKeeper(files, KeepOldest)
	if !ok || idx != 1 {
		t.Fatalf("oldest should pick index 1, got %d", idx)
	}
}

func TestChooseKeeperNewest(t *testing.T) {
	now := time.Now()
	files := []FileInfo{
		{Path: "/a/x", ModTime: now.Add(-time.Hour).UnixNano()},
		{Path: "/b/x", ModTime: now.UnixNano()},
		{Path: "/c/x", ModTime: now.Add(-time.Minute).UnixNano()},
	}
	idx, ok := ChooseKeeper(files, KeepNewest)
	if !ok || idx != 1 {
		t.Fatalf("newest should pick index 1, got %d", idx)
	}
}

func TestChooseKeeperShortestPath(t *testing.T) {
	files := []FileInfo{
		{Path: "/a/b/c/deep/x", ModTime: 0},
		{Path: "/a/short/x", ModTime: 0},
		{Path: "/a/verylongname/x", ModTime: 0},
	}
	idx, ok := ChooseKeeper(files, KeepShortestPath)
	if !ok || idx != 1 {
		t.Fatalf("shortest-path should pick shallowest, got %d", idx)
	}
}

func btrfsTempDir(t *testing.T) string {
	t.Helper()
	base := "/var/tmp"
	if _, err := os.Stat(base); err != nil {
		t.Skip("/var/tmp unavailable")
	}
	dir, err := os.MkdirTemp(base, "sweep-test-")
	if err != nil {
		t.Skipf("cannot create temp dir on /var/tmp: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestApplyWithoutKeepChangesNothing(t *testing.T) {
	home := btrfsTempDir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	root := filepath.Join(home, "data")
	big := make([]byte, 32*1024)
	a := filepath.Join(root, "a.bin")
	b := filepath.Join(root, "b.bin")
	write(t, a, big)
	write(t, b, big)

	opts := Options{Root: root, MinBytes: 1024, Apply: true, Keep: KeepNone}
	Execute(opts, &output.Out{Color: false})

	if _, err := os.Stat(a); err != nil {
		t.Fatal("a.bin must survive when --keep is missing")
	}
	if _, err := os.Stat(b); err != nil {
		t.Fatal("b.bin must survive when --keep is missing")
	}
}

func TestApplyMovesToTrash(t *testing.T) {
	home := btrfsTempDir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	root := filepath.Join(home, "data")
	big := make([]byte, 32*1024)
	a := filepath.Join(root, "a.bin")
	b := filepath.Join(root, "b.bin")
	write(t, a, big)
	write(t, b, big)
	setMtime(t, a, time.Now().Add(-time.Hour))
	setMtime(t, b, time.Now())

	opts := Options{Root: root, MinBytes: 1024, Apply: true, Keep: KeepNewest}
	Execute(opts, &output.Out{Color: false})

	if _, err := os.Stat(b); err != nil {
		t.Fatal("newest file must be kept")
	}
	if _, err := os.Stat(a); err == nil {
		t.Fatal("oldest file should be moved out of place")
	}
	trash := filepath.Join(home, ".local", "share", "Trash", "files")
	entries, err := os.ReadDir(trash)
	if err != nil {
		t.Fatalf("trash dir missing: %v", err)
	}
	found := false
	for _, e := range entries {
		if e.Name() == "a.bin" {
			found = true
		}
	}
	if !found {
		t.Fatalf("a.bin should be in trash, got %v", entries)
	}
}

func TestApplyRespectsProtected(t *testing.T) {
	home := btrfsTempDir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	root := filepath.Join(home, "data")
	big := make([]byte, 32*1024)
	write(t, filepath.Join(root, "a.bin"), big)
	write(t, filepath.Join(home, ".ssh", "b.bin"), big)

	opts := Options{Root: home, MinBytes: 1024, Apply: true, Keep: KeepNewest}
	Execute(opts, &output.Out{Color: false})

	if _, err := os.Stat(filepath.Join(home, ".ssh", "b.bin")); err != nil {
		t.Fatal("protected file must survive")
	}
}
