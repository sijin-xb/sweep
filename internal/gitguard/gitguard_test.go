package gitguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func gitInit(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "t@t")
	run("config", "user.name", "t")
}

func TestCleanRepoIsSafe(t *testing.T) {
	dir := t.TempDir()
	gitInit(t, dir)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "-q", remote).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("remote", "add", "origin", remote)
	run("add", "-A")
	run("commit", "--allow-empty", "-q", "-m", "init")
	run("push", "-q", "-u", "origin", "HEAD")

	build := filepath.Join(dir, "target")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	safe, why := SafeToClean(build)
	if !safe {
		t.Fatalf("clean repo should be safe, got %q", why)
	}
}

func TestDirtyRepoIsUnsafe(t *testing.T) {
	dir := t.TempDir()
	gitInit(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	build := filepath.Join(dir, "target")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	safe, why := SafeToClean(build)
	if safe {
		t.Fatal("dirty repo must not be safe")
	}
	if why == "" {
		t.Fatal("expected a reason")
	}
}

func TestNotARepoIsSafe(t *testing.T) {
	dir := t.TempDir()
	build := filepath.Join(dir, "target")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	safe, _ := SafeToClean(build)
	if !safe {
		t.Fatal("non-repo build dir should be safe")
	}
}

func TestIgnoredBuildDirIsSafeInDirtyRepo(t *testing.T) {
	dir := t.TempDir()
	gitInit(t, dir)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("build/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	build := filepath.Join(dir, "build")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "out"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 工作区脏（有未跟踪源码），但 build/ 被 .gitignore 忽略，应允许清理。
	safe, why := SafeToClean(build)
	if !safe {
		t.Fatalf("ignored build dir should be safe, got %q", why)
	}
}
