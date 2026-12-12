package devscan

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/fsutil"
	"github.com/sijin-xb/sweep/internal/gitguard"
	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/protect"
)

type Options struct {
	Root         string
	Roots        []string
	OlderThan    time.Duration
	HasOlderThan bool
	Apply        bool
	MaxDepth     int
	NoFooter     bool
}

type Found struct {
	Path  string
	Bytes uint64
	Safe  bool
	Note  string
}

type Result struct {
	Found     []Found
	Truncated []string
}

func Scan(cfg config.Config, opts Options) []Found {
	return ScanWith(cfg, opts).Found
}

func ScanWith(cfg config.Config, opts Options) Result {
	if opts.MaxDepth <= 0 {
		opts.MaxDepth = 8
	}
	var res Result
	for _, root := range opts.roots() {
		r := scanRoot(cfg, opts, root)
		res.Found = append(res.Found, r.Found...)
		res.Truncated = append(res.Truncated, r.Truncated...)
	}
	sort.SliceStable(res.Found, func(i, j int) bool { return res.Found[i].Bytes > res.Found[j].Bytes })
	return res
}

func (o Options) roots() []string {
	if o.Root != "" {
		return []string{o.Root}
	}
	if len(o.Roots) > 0 {
		return o.Roots
	}
	return nil
}

func scanRoot(cfg config.Config, opts Options, root string) Result {
	names := cfg.Categories.BuildArtifacts
	now := time.Now()
	rootDepth := depth(root)
	var res Result
	truncated := map[string]bool{}
	var found []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		base := filepath.Base(path)
		if path != root && (base == ".git" || base == ".local") {
			return filepath.SkipDir
		}
		if depth(path)-rootDepth > opts.MaxDepth {
			truncated[path] = true
			return filepath.SkipDir
		}
		if !contains(names, base) {
			return nil
		}
		if protect.IsProtected(path) || cfg.IsWhitelisted(path) || cfg.IsExtraProtected(path) {
			return filepath.SkipDir
		}
		if hasBuildAncestor(path, root, names) {
			return filepath.SkipDir
		}
		if opts.HasOlderThan {
			mtime, ok := newestMtime(path)
			if !ok || now.Sub(mtime) < opts.OlderThan {
				return nil
			}
		}
		found = append(found, path)
		return filepath.SkipDir
	})

	res.Found = make([]Found, len(found))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, p := range found {
		wg.Add(1)
		go func(i int, p string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			safe, note := gitguard.SafeToClean(p)
			size, _ := fsutil.DirSize(p)
			res.Found[i] = Found{Path: p, Bytes: size, Safe: safe, Note: note}
		}(i, p)
	}
	wg.Wait()
	for p := range truncated {
		res.Truncated = append(res.Truncated, p)
	}
	sort.Strings(res.Truncated)
	return res
}

func depth(path string) int {
	n := 0
	for _, c := range path {
		if c == filepath.Separator {
			n++
		}
	}
	return n
}

func newestMtime(path string) (time.Time, bool) {
	var newest time.Time
	found := false
	_ = filepath.WalkDir(path, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
			found = true
		}
		return nil
	})
	return newest, found
}

func Execute(cfg config.Config, opts Options, o *output.Out) uint64 {
	home := protect.Home()
	res := ScanWith(cfg, opts)
	var total uint64
	for _, f := range res.Found {
		display := output.Shorten(f.Path, home)
		if !f.Safe {
			fmt.Printf("%s %s %s\n", o.Yellow("跳过"), display, o.Dim(f.Note))
			continue
		}
		if !opts.Apply {
			fmt.Printf("%s %s %s\n", o.Dim("预览"), display, output.Human(f.Bytes))
			total += f.Bytes
			continue
		}
		if err := fsutil.RemoveTree(f.Path); err != nil {
			fmt.Printf("%s %s %v\n", o.Red("错误"), display, err)
			continue
		}
		fmt.Printf("%s %s\n", o.Green("已删除"), display)
		total += f.Bytes
	}
	if opts.Apply {
		fmt.Printf("\n%s %s\n", o.Bold("已释放："), output.Human(total))
	} else {
		fmt.Printf("\n%s %s\n", o.Bold("预计可释放："), output.Human(total))
		if !opts.NoFooter {
			fmt.Println(o.Dim("仅预览，未改动任何文件。加 --apply 执行"))
		}
	}
	PrintTruncated(o, res.Truncated, opts.MaxDepth)
	return total
}

func PrintTruncated(o *output.Out, truncated []string, maxDepth int) {
	if len(truncated) == 0 {
		return
	}
	fmt.Printf("\n%s 有 %d 个目录深度超过 %d 层未扫描，可能漏检：\n",
		o.Yellow("提示："), len(truncated), maxDepth)
	home := protect.Home()
	for _, p := range truncated {
		fmt.Printf("  %s\n", output.Shorten(p, home))
	}
	fmt.Println(o.Dim("加大 --max-depth 可扫描更深"))
}

func ParseAge(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, fmt.Errorf("时长为空")
	}
	unit := raw[len(raw)-1]
	numPart := raw[:len(raw)-1]
	var n uint64
	if _, err := fmt.Sscanf(numPart, "%d", &n); err != nil {
		return 0, fmt.Errorf("时长格式不对：%s", raw)
	}
	var days uint64
	switch unit {
	case 'd':
		days = n
	case 'w':
		days = n * 7
	case 'm':
		days = n * 30
	case 'y':
		days = n * 365
	default:
		return 0, fmt.Errorf("时长单位不对：%s（用 d/w/m/y）", raw)
	}
	return time.Duration(days) * 24 * time.Hour, nil
}

func hasBuildAncestor(path, root string, names []string) bool {
	cur := filepath.Dir(path)
	for {
		if cur == root || !isUnder(cur, root) {
			return false
		}
		if contains(names, filepath.Base(cur)) {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}

func isUnder(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !startsWithDotDot(rel)
}

func startsWithDotDot(rel string) bool {
	return len(rel) >= 2 && rel[0] == '.' && rel[1] == '.'
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
