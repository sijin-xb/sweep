package gitguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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
	return inspectRepo(repo)
}

var (
	cacheMu sync.Mutex
	cache   = map[string]State{}
)

func inspectRepo(repo string) State {
	cacheMu.Lock()
	if st, ok := cache[repo]; ok {
		cacheMu.Unlock()
		return st
	}
	cacheMu.Unlock()

	st := inspectUncached(repo)

	cacheMu.Lock()
	cache[repo] = st
	cacheMu.Unlock()
	return st
}

func inspectUncached(repo string) State {
	st := State{Repo: true}
	out, ok := git(repo, "status", "--porcelain=v2", "--branch")
	if !ok {
		return st
	}
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.ab "):
			fields := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
			if len(fields) == 2 && strings.HasPrefix(fields[0], "+") {
				if n, err := strconv.Atoi(fields[0][1:]); err == nil {
					st.Upstream = true
					st.Unpushed = n
				}
			}
		case line == "" || strings.HasPrefix(line, "#"):
		default:
			st.Dirty++
		}
	}
	return st
}

// ignored reports whether the repository itself declares path disposable via
// .gitignore. Ignored build output cannot contain tracked work, so a dirty
// working tree elsewhere in the repo must not block removing it.
func ignored(repo, path string) bool {
	rel, err := filepath.Rel(repo, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	_, ok := git(repo, "check-ignore", "-q", rel)
	return ok
}

func SafeToClean(path string) (bool, string) {
	repo, ok := Root(path)
	if !ok {
		return true, "非 git 仓库"
	}
	if ignored(repo, path) {
		return true, "构建产物已被 .gitignore 忽略"
	}
	st := inspectRepo(repo)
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

func dirtyText(n int) string {
	return strconv.Itoa(n) + " 处未提交改动"
}

func unpushedText(n int) string {
	return strconv.Itoa(n) + " 个未推送提交"
}
