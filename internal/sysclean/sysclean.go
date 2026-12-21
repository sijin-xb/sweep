// Package sysclean covers system-wide maintenance outside the home directory:
// systemd coredumps, the journal, and .pacnew files.
package sysclean

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/fsutil"
	"github.com/sijin-xb/sweep/internal/output"
)

const (
	CoredumpDir  = "/var/lib/systemd/coredump"
	JournalLimit = "100M"
)

// Categories returns the system-maintenance category handled by clean.
func Categories() []string {
	return []string{"system-maintenance"}
}

type Report struct {
	CoredumpFiles int
	CoredumpBytes uint64
	JournalBytes  uint64
	Pacnew        []string
}

func Scan() Report {
	var r Report
	entries, err := os.ReadDir(CoredumpDir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if fi, err := e.Info(); err == nil {
				r.CoredumpFiles++
				r.CoredumpBytes += uint64(fi.Size())
			}
		}
	}
	r.JournalBytes = journalBytes()
	r.Pacnew = pacnewFiles()
	return r
}

var journalRe = regexp.MustCompile(`take up ([0-9.]+)\s*([KMGTP]?)i?B?`)

func journalBytes() uint64 {
	if !fsutil.Which("journalctl") {
		return 0
	}
	out, err := exec.Command("journalctl", "--disk-usage").Output()
	if err != nil {
		return 0
	}
	m := journalRe.FindStringSubmatch(string(out))
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	mult := map[string]float64{"": 1, "K": 1 << 10, "M": 1 << 20, "G": 1 << 30, "T": 1 << 40, "P": 1 << 50}[m[2]]
	return uint64(v * mult)
}

func pacnewFiles() []string {
	var out []string
	_ = filepath.WalkDir("/etc", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".pacnew") || strings.HasSuffix(path, ".pacsave") {
			out = append(out, path)
		}
		return nil
	})
	return out
}

// Items reports the reclaimable system maintenance entries for scan --system.
func Items() []config.Item {
	r := Scan()
	var out []config.Item
	if r.CoredumpBytes > 0 {
		out = append(out, config.Item{
			Category: "system-maintenance",
			Path:     CoredumpDir,
			Bytes:    r.CoredumpBytes,
			Risk:     "low",
			Action:   "remove",
			Note:     fmt.Sprintf("%d 个 coredump，需要 root：sudo sweep clean --apply", r.CoredumpFiles),
		})
	}
	if r.JournalBytes > 100<<20 {
		out = append(out, config.Item{
			Category: "system-maintenance",
			Path:     "/var/log/journal",
			Bytes:    r.JournalBytes - 100<<20,
			Risk:     "low",
			Action:   "remove",
			Note:     fmt.Sprintf("journal 当前 %s，可压缩到 %s", output.Human(r.JournalBytes), JournalLimit),
		})
	}
	return out
}

// sudoCmd builds a command, prefixing sudo when not running as root.
func sudoCmd(name string, args ...string) *exec.Cmd {
	if os.Geteuid() == 0 {
		return exec.Command(name, args...)
	}
	return exec.Command("sudo", append([]string{name}, args...)...)
}

func run(cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "password") || strings.Contains(msg, "sudo") {
			return fmt.Errorf("需要 root 权限：请运行 sudo sweep clean --apply")
		}
		return fmt.Errorf("%s: %v: %s", cmd.String(), err, msg)
	}
	return nil
}

func CleanCoredumps() error {
	if _, err := os.Stat(CoredumpDir); err != nil {
		return nil
	}
	return run(sudoCmd("find", CoredumpDir, "-maxdepth", "1", "-type", "f", "-name", "core.*", "-delete"))
}

func VacuumJournal() error {
	if !fsutil.Which("journalctl") {
		return nil
	}
	return run(sudoCmd("journalctl", "--vacuum-size="+JournalLimit))
}
