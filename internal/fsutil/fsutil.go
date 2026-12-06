package fsutil

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

func DirSize(path string) (uint64, error) {
	var total uint64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.Mode().IsRegular() {
			total += uint64(info.Size())
		}
		return nil
	})
	return total, err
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
	if Which("gio") {
		cmd := exec.Command("gio", "trash", "--empty")
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		if !isUnsupportedMount(string(out)) {
			return &execError{msg: strings.TrimSpace(string(out)), err: err}
		}
	}
	return os.RemoveAll(LocalTrashDir())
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
