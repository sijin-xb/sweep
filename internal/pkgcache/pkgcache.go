package pkgcache

import (
	"bufio"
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
	"github.com/sijin-xb/sweep/internal/protect"
)

const DefaultPacmanCacheDir = "/var/cache/pacman/pkg"

type Plan struct {
	Candidates int
	Bytes      uint64
}

// CacheDirs returns the CacheDir entries from /etc/pacman.conf, or the
// pacman default when none are configured.
func CacheDirs() []string {
	f, err := os.Open("/etc/pacman.conf")
	if err != nil {
		return []string{DefaultPacmanCacheDir}
	}
	defer f.Close()
	var dirs []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "CacheDir") {
			continue
		}
		_, rest, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		for _, d := range strings.Fields(rest) {
			if d != "" {
				dirs = append(dirs, filepath.Clean(d))
			}
		}
	}
	if len(dirs) == 0 {
		return []string{DefaultPacmanCacheDir}
	}
	return dirs
}

func HasPaccache() bool {
	return fsutil.Which("paccache")
}

func HasPacman() bool {
	return fsutil.Which("pacman")
}

var dryRunRe = regexp.MustCompile(`finished dry run:\s*(\d+)\s+candidates\s*\(disk space saved:\s*([0-9.]+)\s*([KMGTP]?i?B)\)`)

func parseDryRun(out string) (Plan, bool) {
	m := dryRunRe.FindStringSubmatch(out)
	if m == nil {
		return Plan{}, false
	}
	n, _ := strconv.Atoi(m[1])
	v, _ := strconv.ParseFloat(m[2], 64)
	mult := map[string]float64{
		"B": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40,
		"KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12,
	}[m[3]]
	if mult == 0 {
		mult = 1
	}
	return Plan{Candidates: n, Bytes: uint64(v * mult)}, true
}

func dryRun(dir string, args ...string) (Plan, error) {
	full := append([]string{"-d", "-v", "-c", dir}, args...)
	out, err := exec.Command("paccache", full...).CombinedOutput()
	if err != nil {
		return Plan{}, fmt.Errorf("paccache %s: %v: %s", strings.Join(full, " "), err, strings.TrimSpace(string(out)))
	}
	if strings.Contains(string(out), "no candidate packages found") {
		return Plan{}, nil
	}
	p, ok := parseDryRun(string(out))
	if !ok {
		return Plan{}, fmt.Errorf("无法解析 paccache 输出：%s", strings.TrimSpace(string(out)))
	}
	return p, nil
}

// Preview computes what Apply would remove.
// all=false keeps the newest cached version of each installed package and
// drops every uninstalled package (pacman -Sc); all=true drops everything
// (pacman -Scc).
func Preview(all bool) (Plan, error) {
	if !HasPaccache() {
		return Plan{}, fmt.Errorf("未找到 paccache（pacman-contrib）")
	}
	var total Plan
	for _, d := range CacheDirs() {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			continue
		}
		keep := "1"
		if all {
			keep = "0"
		}
		p1, err := dryRun(d, "-k", keep)
		if err != nil {
			return total, err
		}
		p2, err := dryRun(d, "-u", "-k", "0")
		if err != nil {
			return total, err
		}
		total.Candidates += p1.Candidates + p2.Candidates
		total.Bytes += p1.Bytes + p2.Bytes
	}
	return total, nil
}

// Apply runs paccache for real. interactive=true lets sudo prompt on the
// terminal; otherwise sudo -n is used and a missing sudo session is an error.
func Apply(all bool, interactive bool, o *output.Out) error {
	if !HasPaccache() {
		return fmt.Errorf("未找到 paccache（pacman-contrib）")
	}
	keep := "1"
	if all {
		keep = "0"
	}
	base := []string{"paccache"}
	if os.Geteuid() != 0 {
		if interactive {
			base = []string{"sudo", "paccache"}
		} else {
			base = []string{"sudo", "-n", "paccache"}
		}
	}
	for _, d := range CacheDirs() {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			continue
		}
		steps := [][]string{
			{"-r", "-c", d, "-k", keep},
			{"-r", "-u", "-c", d, "-k", "0"},
		}
		for _, args := range steps {
			cmd := exec.Command(base[0], append(append([]string{}, base[1:]...), args...)...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				if os.Geteuid() != 0 && strings.Contains(string(out), "sudo") {
					return fmt.Errorf("需要 root 权限：请运行 sudo sweep clean --apply")
				}
				return fmt.Errorf("paccache %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
			}
		}
	}
	return nil
}

// Items returns scan entries for the system package cache and stale AUR
// build clones. all controls how much of the pacman cache is reported.
func Items(all bool) []config.Item {
	var out []config.Item
	if HasPacman() && HasPaccache() {
		if p, err := Preview(all); err == nil && p.Candidates > 0 {
			dirs := CacheDirs()
			note := fmt.Sprintf("%d 个旧包，需要 root：sudo sweep clean --apply", p.Candidates)
			if all {
				note = fmt.Sprintf("%d 个包（--all 等价 -Scc），需要 root：sudo sweep clean --all --apply", p.Candidates)
			}
			out = append(out, config.Item{
				Category: "system-package-cache",
				Path:     dirs[0],
				Bytes:    p.Bytes,
				Risk:     "low",
				Action:   "remove",
				Note:     note,
			})
		}
	}
	out = append(out, AurItems()...)
	return out
}

// Categories returns the package-cache categories handled by clean.
func Categories() []string {
	return []string{"system-package-cache", "aur-build-cache"}
}

// RefreshSudo removes the cached sudo credential so a later Apply can prompt
// again if the first elevation was only for this process.
func RefreshSudo() {
	_ = exec.Command("sudo", "-k").Run()
}

var installedPackages = func() map[string]bool {
	if !HasPacman() {
		return nil
	}
	out, err := exec.Command("pacman", "-Qq").Output()
	if err != nil {
		return nil
	}
	set := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			set[line] = true
		}
	}
	return set
}

func AurItems() []config.Item {
	installed := installedPackages()
	if installed == nil {
		return nil
	}
	home := protect.Home()
	var out []config.Item
	for _, base := range []string{
		filepath.Join(home, ".cache", "paru", "clone"),
		filepath.Join(home, ".cache", "yay"),
	} {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if installed[e.Name()] {
				continue
			}
			p := filepath.Join(base, e.Name())
			if protect.IsProtected(p) {
				continue
			}
			size, _ := fsutil.DirSize(p)
			out = append(out, config.Item{
				Category: "aur-build-cache",
				Path:     p,
				Bytes:    size,
				Risk:     "low",
				Action:   "remove",
				Note:     "未安装的 AUR 构建目录",
			})
		}
	}
	return out
}
