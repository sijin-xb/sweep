package gitguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type State struct {
	Repo     bool
	Dirty    int
	Unpushed int
	Upstream bool
}

func Root(path string) (string, bool) {
	cur, err := filepath.Abs(path)
	if err != nil {
		cur = path
	}
	if fi, err := os.Stat(cur); err == nil && !fi.IsDir() {
		cur = filepath.Dir(cur)
	}
	for {
		if fi, err := os.Stat(filepath.Join(cur, ".git")); err == nil && fi.IsDir() {
			return cur, true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		cur = parent
	}
}

func git(repo string, args ...string) (string, bool) {
	full := append([]string{"-C", repo}, args...)
	out, err := exec.Command("git", full...).Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

func Inspect(path string) State {
	repo, ok := Root(path)
	if !ok {
		return State{}
	}
	st := State{Repo: true}
	if out, ok := git(repo, "status", "--porcelain"); ok {
		st.Dirty = countLines(out)
	}
	if _, ok := git(repo, "rev-parse", "--abbrev-ref", "@{u}"); ok {
		st.Upstream = true
		if out, ok := git(repo, "rev-list", "--count", "@{u}..HEAD"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(out)); err == nil {
				st.Unpushed = n
			}
		}
	}
	return st
}

func SafeToClean(path string) (bool, string) {
	st := Inspect(path)
	if !st.Repo {
		return true, "非 git 仓库"
	}
	if !st.Upstream {
		if st.Dirty > 0 {
			return false, dirtyText(st.Dirty) + "，且无 upstream"
		}
		return false, "无 upstream，无法确认已推送"
	}
	if st.Dirty > 0 && st.Unpushed > 0 {
		return false, dirtyText(st.Dirty) + "，" + unpushedText(st.Unpushed)
	}
	if st.Dirty > 0 {
		return false, dirtyText(st.Dirty)
	}
	if st.Unpushed > 0 {
		return false, unpushedText(st.Unpushed)
	}
	return true, "工作区干净"
}

func countLines(s string) int {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func dirtyText(n int) string {
	return strconv.Itoa(n) + " 处未提交改动"
}

func unpushedText(n int) string {
	return strconv.Itoa(n) + " 个未推送提交"
}
