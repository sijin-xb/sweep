package clean

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/output"
)

func quiet() *output.Out {
	return &output.Out{Color: false}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string)
	go func() {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		done <- buf.String()
	}()
	fn()
	w.Close()
	os.Stdout = old
	return <-done
}

func setup(t *testing.T) (string, config.Config) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cfg := config.Default()
	cfg.Trash = true
	return home, cfg
}

func TestDryRunDoesNotTouchFiles(t *testing.T) {
	home, cfg := setup(t)
	dir := filepath.Join(home, ".cache", "go-build")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "obj")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	items := []config.Item{{Category: "language-cache", Path: dir, Bytes: 4, Risk: "low", Action: "remove"}}
	captureStdout(t, func() { Execute(cfg, items, false, quiet()) })
	if _, err := os.Stat(file); err != nil {
		t.Fatal("dry-run must not delete files")
	}
}

func TestApplyRemovesBuildArtifacts(t *testing.T) {
	home, cfg := setup(t)
	dir := filepath.Join(home, "proj", "target")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	items := []config.Item{{Category: "build-artifacts", Path: dir, Bytes: 1, Risk: "low", Action: "remove"}}
	captureStdout(t, func() { Execute(cfg, items, true, quiet()) })
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("build dir should be removed on apply")
	}
}

func TestApplySkipsProtected(t *testing.T) {
	home, cfg := setup(t)
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	items := []config.Item{{Category: "language-cache", Path: dir, Bytes: 1, Risk: "low", Action: "remove"}}
	rep := Execute(cfg, items, true, quiet())
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("protected dir must survive")
	}
	if len(rep.Errors) == 0 {
		t.Fatal("expected a protection error")
	}
}

func TestApplySkipsDirtyRepoBuildDir(t *testing.T) {
	home, cfg := setup(t)
	repo := filepath.Join(home, "proj")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(repo, "target")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	items := []config.Item{{Category: "build-artifacts", Path: dir, Bytes: 1, Risk: "low", Action: "remove"}}
	captureStdout(t, func() { Execute(cfg, items, true, quiet()) })
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("dirty repo build dir must survive")
	}
}

func TestTrashCategoryIsPendingNotDeleted(t *testing.T) {
	home, cfg := setup(t)
	trash := filepath.Join(home, ".local", "share", "Trash")
	if err := os.MkdirAll(filepath.Join(trash, "files"), 0o700); err != nil {
		t.Fatal(err)
	}
	items := []config.Item{{Category: "trash", Path: trash, Bytes: 1, Risk: "pending", Action: "empty-manually"}}
	captureStdout(t, func() { Execute(cfg, items, true, quiet()) })
	if _, err := os.Stat(trash); err != nil {
		t.Fatal("trash must not be deleted by clean")
	}
}
