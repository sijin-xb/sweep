package fsutil

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const BtrfsMagic = 0x9123683E

func FsType(path string) string {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return "unknown"
	}
	switch uint32(st.Type) {
	case BtrfsMagic:
		return "btrfs"
	case 0xEF53:
		return "ext4"
	case 0x58465342:
		return "xfs"
	case 0x01021994:
		return "tmpfs"
	case 0x794c7630:
		return "overlay"
	case 0x2FC12FC1:
		return "zfs"
	default:
		return "other"
	}
}

func Which(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

func HasSnapper() bool {
	if Which("snapper") {
		return true
	}
	_, err := os.Stat("/.snapshots")
	return err == nil
}

func HasTimeshift() bool {
	return Which("timeshift")
}

func DfUsed(path string) (uint64, error) {
	out, err := exec.Command("df", "--output=used", "-B1", path).Output()
	if err != nil {
		return 0, err
	}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	sc.Scan()
	if !sc.Scan() {
		return 0, os.ErrInvalid
	}
	fields := strings.Fields(sc.Text())
	if len(fields) == 0 {
		return 0, os.ErrInvalid
	}
	return strconv.ParseUint(fields[0], 10, 64)
}

// WalkParallel traverses root depth-first, descending into subdirectories
// concurrently. visit is called for non-directory entries; skipDir prunes a
// directory by name. Symlinks are reported as entries, not followed.
func WalkParallel(root string, skipDir func(name string) bool, visit func(path string, d os.DirEntry)) {
	sem := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	var walk func(string)
	walk = func(p string) {
		ents, err := os.ReadDir(p)
		if err != nil {
			return
		}
		for _, e := range ents {
			if e.IsDir() {
				if skipDir != nil && skipDir(e.Name()) {
					continue
				}
				child := filepath.Join(p, e.Name())
				wg.Add(1)
				select {
				case sem <- struct{}{}:
					go func(q string) {
						defer wg.Done()
						defer func() { <-sem }()
						walk(q)
					}(child)
				default:
					walk(child)
					wg.Done()
				}
				continue
			}
			visit(filepath.Join(p, e.Name()), e)
		}
	}
	walk(root)
	wg.Wait()
}

func DirSize(path string) (uint64, error) {
	var total atomic.Uint64
	WalkParallel(path, nil, func(_ string, d os.DirEntry) {
		if fi, err := d.Info(); err == nil && fi.Mode().IsRegular() {
			total.Add(uint64(fi.Size()))
		}
	})
	return total.Load(), nil
}

func TrashDir() string {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(homeDir(), ".local", "share")
	}
	return filepath.Join(data, "Trash")
}

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "/"
}

func TrashSize() uint64 {
	n := uint64(0)
	if files := filepath.Join(TrashDir(), "files"); dirExists(files) {
		if s, err := DirSize(files); err == nil {
			n += s
		}
	}
	if dirExists(LocalTrashDir()) {
		if s, err := DirSize(LocalTrashDir()); err == nil {
			n += s
		}
	}
	return n
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func MoveToTrash(path string) (string, error) {
	if Which("gio") {
		cmd := exec.Command("gio", "trash", path)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return "", nil
		}
		if !isUnsupportedMount(string(out)) {
			return "", &execError{msg: strings.TrimSpace(string(out)), err: err}
		}
	}
	return moveToLocalTrash(path)
}

func EmptyTrash() error {
	var firstErr error
	if Which("gio") {
		cmd := exec.Command("gio", "trash", "--empty")
		out, err := cmd.CombinedOutput()
		if err != nil && !isUnsupportedMount(string(out)) {
			firstErr = &execError{msg: strings.TrimSpace(string(out)), err: err}
		}
	}
	// sweep 自己的本地回收目录不经 gio，始终单独清空。
	if err := os.RemoveAll(LocalTrashDir()); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func isUnsupportedMount(msg string) bool {
	return strings.Contains(msg, "not supported") || strings.Contains(msg, "不支持")
}

func LocalTrashDir() string {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(homeDir(), ".local", "share")
	}
	return filepath.Join(data, "sweep", "trash")
}

func moveToLocalTrash(path string) (string, error) {
	dir := LocalTrashDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Base(path)
	dst := filepath.Join(dir, base)
	if _, err := os.Lstat(dst); err == nil {
		stamp := time.Now().Format("20060102-150405")
		dst = filepath.Join(dir, stamp+"-"+base)
	}
	if err := os.Rename(path, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func RemoveTree(path string) error {
	return os.RemoveAll(path)
}

type execError struct {
	msg string
	err error
}

func (e *execError) Error() string {
	if e.msg == "" {
		return e.err.Error()
	}
	return e.msg
}
