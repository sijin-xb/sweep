package manifest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sijin-xb/sweep/internal/output"
)

func setup(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func TestUndoRestoresMoves(t *testing.T) {
	home := setup(t)
	original := filepath.Join(home, "old", "file.txt")
	current := filepath.Join(home, "new", "file.txt")
	if err := os.MkdirAll(filepath.Dir(current), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(current, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Append(Entry{Kind: "move", Original: original, Current: current}); err != nil {
		t.Fatal(err)
	}
	n, err := Undo(true, &output.Out{Color: false})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected 1 restore, got %d", n)
	}
	if _, err := os.Stat(original); err != nil {
		t.Fatal("original path should be restored")
	}
	if _, err := os.Stat(current); !os.IsNotExist(err) {
		t.Fatal("current path should be gone")
	}
}

func TestUndoSkipsConflicts(t *testing.T) {
	home := setup(t)
	original := filepath.Join(home, "old.txt")
	current := filepath.Join(home, "new.txt")
	if err := os.WriteFile(original, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(current, []byte("move"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Append(Entry{Kind: "move", Original: original, Current: current}); err != nil {
		t.Fatal(err)
	}
	n, err := Undo(true, &output.Out{Color: false})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("conflict must not restore, got %d", n)
	}
	if _, err := os.Stat(current); err != nil {
		t.Fatal("conflicting source must be preserved")
	}
}

func TestCleanRecordsDoNotRestore(t *testing.T) {
	home := setup(t)
	_ = home
	rows := []struct {
		Path  string
		Bytes uint64
	}{{Path: "/tmp/x", Bytes: 10}}
	if err := RecordClean(rows); err != nil {
		t.Fatal(err)
	}
	n, err := Undo(true, &output.Out{Color: false})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("clean records are not restorable, got %d", n)
	}
}
