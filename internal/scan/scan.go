package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/fsutil"
	"github.com/sijin-xb/sweep/internal/gitguard"
	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/protect"
)

type Options struct {
	MaxDepth int
}

type Result struct {
	Items     []config.Item
	Truncated []string
}

func Scan(cfg config.Config) []config.Item {
	return ScanWith(cfg, Options{MaxDepth: 8}).Items
}

func ScanWith(cfg config.Config, opts Options) Result {
	if opts.MaxDepth <= 0 {
		opts.MaxDepth = 8
	}
	var res Result
	items := &res.Items

	type cacheHit struct {
		category, raw, risk, action string
		path                        string
		bytes                       uint64
	}
	var cacheJobs []cacheHit
	for _, c := range []struct {
		category, risk, action string
		dirs                   []string
	}{
		{"package-cache", "low", "remove", cfg.Categories.PackageCache},
		{"language-cache", "low", "remove", cfg.Categories.LanguageCache},
		{"editor-cache", "low", "remove", cfg.Categories.EditorCache},
		{"old-versions", "medium", "review", cfg.Categories.OldVersions},
	} {
		for _, raw := range c.dirs {
			p := cfg.Expand(raw)
			fi, err := os.Stat(p)
			if err != nil || !fi.IsDir() {
				continue
			}
			if protect.IsProtected(p) || cfg.IsWhitelisted(p) || cfg.IsExtraProtected(p) {
				continue
			}
			cacheJobs = append(cacheJobs, cacheHit{c.category, raw, c.risk, c.action, p, 0})
		}
	}

	cacheSizes := make([]uint64, len(cacheJobs))
	var cacheWg sync.WaitGroup
	for i, job := range cacheJobs {
		cacheWg.Add(1)
		go func(i int, p string) {
			defer cacheWg.Done()
			size, _ := fsutil.DirSize(p)
			cacheSizes[i] = size
		}(i, job.path)
	}

	rootsCh := make(chan []string, 1)
	go func() { rootsCh <- buildRoots(cfg) }()

	for _, root := range <-rootsCh {
		findBuildDirs(cfg, items, &res, root, opts.MaxDepth)
	}
	cacheWg.Wait()

	for i, job := range cacheJobs {
		if cacheSizes[i] == 0 {
			continue
		}
		*items = append(*items, config.Item{
			Category: job.category,
			Path:     job.path,
			Bytes:    cacheSizes[i],
			Risk:     job.risk,
			Action:   job.action,
		})
	}

	if n := fsutil.TrashSize(); n > 0 {
		*items = append(*items, config.Item{
			Category: "trash",
			Path:     fsutil.TrashDir(),
			Bytes:    n,
			Risk:     "pending",
			Action:   "empty-manually",
			Note:     "in trash, not yet freed",
		})
	}

	sort.SliceStable(*items, func(i, j int) bool { return (*items)[i].Bytes > (*items)[j].Bytes })
	return res
}

func buildRoots(cfg config.Config) []string {
	home := protect.Home()
	var roots []string
	for _, raw := range cfg.DevRoots {
		p := cfg.Expand(raw)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			roots = append(roots, p)
		}
	}
	entries, err := os.ReadDir(home)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			p := filepath.Join(home, e.Name())
			if fi, err := os.Stat(filepath.Join(p, ".git")); err == nil && fi.IsDir() {
				roots = append(roots, p)
			}
		}
	}
	sort.Strings(roots)
	var out []string
	seen := map[string]bool{}
	for _, r := range roots {
		if seen[r] || cfg.IsWhitelisted(r) || cfg.IsExtraProtected(r) {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

func findBuildDirs(cfg config.Config, items *[]config.Item, res *Result, root string, maxDepth int) {
	names := cfg.Categories.BuildArtifacts
	rootDepth := depth(root)
	truncated := map[string]bool{}
	var found []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		base := filepath.Base(path)
		if path != root && (base == ".git" || base == ".local" || base == ".cargo" || base == ".rustup" || base == ".npm-global" || base == "go") {
			return filepath.SkipDir
		}
		if depth(path)-rootDepth > maxDepth {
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
		found = append(found, path)
		return filepath.SkipDir
	})

	entries := make([]config.Item, len(found))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, p := range found {
		wg.Add(1)
		go func(i int, p string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			safe, why := gitguard.SafeToClean(p)
			size, _ := fsutil.DirSize(p)
			action := "remove"
			risk := "low"
			if !safe {
				action = "skip"
				risk = "high"
			}
			entries[i] = config.Item{
				Category: "build-artifacts",
				Path:     p,
				Bytes:    size,
				Risk:     risk,
				Action:   action,
				Note:     why,
			}
		}(i, p)
	}
	wg.Wait()
	*items = append(*items, entries...)
	for p := range truncated {
		res.Truncated = append(res.Truncated, p)
	}
	sort.Strings(res.Truncated)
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

func PrintItems(o *output.Out, items []config.Item) {
	home := protect.Home()
	rows := make([][]string, 0, len(items))
	var total uint64
	for _, i := range items {
		rows = append(rows, []string{
			i.Category,
			output.Shorten(i.Path, home),
			output.Human(i.Bytes),
			i.Risk,
			i.Action,
			i.Note,
		})
		total += i.Bytes
	}
	os.Stdout.WriteString(output.Table([]string{"类别", "路径", "体积", "风险", "操作", "备注"}, rows))
	os.Stdout.WriteString("\n" + o.Bold("合计") + " 预计可释放：" + output.Human(total) + "\n")
}

func PrintTruncated(o *output.Out, truncated []string, maxDepth int) {
	if len(truncated) == 0 {
		return
	}
	fmt.Fprintf(os.Stdout, "\n%s 有 %d 个目录深度超过 %d 层未扫描，可能漏检：\n",
		o.Yellow("提示："), len(truncated), maxDepth)
	home := protect.Home()
	limit := len(truncated)
	if limit > 10 {
		limit = 10
	}
	for _, p := range truncated[:limit] {
		fmt.Fprintf(os.Stdout, "  %s\n", output.Shorten(p, home))
	}
	if len(truncated) > limit {
		fmt.Fprintf(os.Stdout, "  %s\n", o.Dim(fmt.Sprintf("……另有 %d 个", len(truncated)-limit)))
	}
	fmt.Fprintln(os.Stdout, o.Dim("加大 --max-depth 可扫描更深"))
}

func Hints(o *output.Out, home string) {
	if fsutil.FsType(home) == "btrfs" {
		os.Stdout.WriteString(o.Dim("提示：检测到 btrfs。预估值为上限，快照或 reflink 会让实际释放低于显示值") + "\n")
	}
	if fsutil.HasSnapper() {
		os.Stdout.WriteString(o.Yellow("提示：检测到 snapper。快照可能占用已释放的块，可用 snapper list 查看") + "\n")
	}
	if fsutil.HasTimeshift() {
		os.Stdout.WriteString(o.Yellow("提示：检测到 timeshift。快照可能占用空间") + "\n")
	}
}
