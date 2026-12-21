// Package builddir holds the directory-walk helpers shared by scan and devscan.
package builddir

import (
	"path/filepath"
)

// Depth counts path separators, giving a cheap relative depth measure.
func Depth(path string) int {
	n := 0
	for _, c := range path {
		if c == filepath.Separator {
			n++
		}
	}
	return n
}

// Contains reports whether list contains s.
func Contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// IsUnder reports whether path is strictly below root.
func IsUnder(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !startsWithDotDot(rel)
}

func startsWithDotDot(rel string) bool {
	return len(rel) >= 2 && rel[0] == '.' && rel[1] == '.'
}

// HasBuildAncestor reports whether a parent directory of path (below root) is
// itself a build directory name, so nested matches are not listed twice.
func HasBuildAncestor(path, root string, names []string) bool {
	cur := filepath.Dir(path)
	for {
		if cur == root || !IsUnder(cur, root) {
			return false
		}
		if Contains(names, filepath.Base(cur)) {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}
