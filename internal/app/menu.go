package app

import (
	"fmt"
	"os"
	"strconv"

	"github.com/sijin-xb/sweep/internal/clean"
	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/devscan"
	"github.com/sijin-xb/sweep/internal/dupes"
	"github.com/sijin-xb/sweep/internal/fsutil"
	"github.com/sijin-xb/sweep/internal/manifest"
	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/protect"
	"github.com/sijin-xb/sweep/internal/scan"
	"github.com/sijin-xb/sweep/internal/tui"
)

func interactive() bool {
	return output.IsTerminal(os.Stdin.Fd())
}

func MainMenu(o *output.Out) {
	p := tui.New(os.Stdin, os.Stdout)
	cfg := loadConfig(o)
	for {
		i, ok := p.Choose("sweep · 磁盘清理", []tui.Option{
			{Label: "扫描占用", Hint: "只读，按类别列出可清理项"},
			{Label: "清理缓存", Hint: "包缓存、语言缓存、编辑器缓存、构建产物、系统维护"},
			{Label: "清理旧构建", Hint: "扫描开发目录下长期没动过的构建产物"},
			{Label: "查找重复文件", Hint: "按内容哈希比对"},
			{Label: "回滚移动记录", Hint: "按 manifest 倒序恢复"},
			{Label: "退出"},
		})
		if !ok || i == 5 {
			return
		}
		switch i {
		case 0:
			runScan(cfg, o)
		case 1:
			CleanMenu(cfg, o)
		case 2:
			DevMenu(cfg, o)
		case 3:
			DupesMenu(o)
		case 4:
			UndoMenu(o)
		}
	}
}

func runScan(cfg config.Config, o *output.Out) {
	res := scan.ScanWith(cfg, scan.Options{MaxDepth: 8})
	res.Items = withSystem(res.Items, false)
	scan.PrintItems(o, res.Items)
	scan.PrintTruncated(o, res.Truncated, 8)
	scan.Hints(o, protect.Home())
}

func CleanMenu(cfg config.Config, o *output.Out) {
	p := tui.New(os.Stdin, os.Stdout)
	items := withSystem(scan.Scan(cfg), false)
	if len(items) == 0 {
		fmt.Println("没有可清理项")
		return
	}

	strategy, ok := p.Choose("选择清理策略", []tui.Option{
		{Label: "缓存和构建产物", Hint: fmt.Sprintf("可直接清理 %s（含系统项）", output.Human(cleanableBytes(items)))},
		{Label: "只清缓存", Hint: "包管理器、工具链、编辑器缓存，不动项目目录"},
		{Label: "只清构建产物", Hint: "target、node_modules 等，删了能重建"},
		{Label: "按类别挑选"},
		{Label: "返回"},
	})
	if !ok || strategy == 4 {
		return
	}

	var chosen []config.Item
	switch strategy {
	case 0:
		chosen = items
	case 1:
		chosen = filterCategory(items, map[string]bool{
			"package-cache": true, "language-cache": true, "editor-cache": true,
			"system-package-cache": true, "system-maintenance": true,
		})
	case 2:
		chosen = filterCategory(items, map[string]bool{"build-artifacts": true})
	case 3:
		cats := categories(items)
		opts := make([]tui.Option, len(cats))
		for j, c := range cats {
			opts[j] = tui.Option{
				Label: categoryLabel(c.name),
				Hint:  fmt.Sprintf("%s · %d 项", output.Human(c.bytes), c.count),
			}
		}
		picked, ok := p.ChooseMany("选择类别", opts)
		if !ok {
			return
		}
		want := map[string]bool{}
		for _, k := range picked {
			want[cats[k].name] = true
		}
		chosen = filterCategory(items, want)
	}

	if len(chosen) == 0 {
		fmt.Println("该策略下没有可清理项")
		return
	}
	homeItems, sysItems := splitItems(chosen)
	clean.Preview(cfg, homeItems, o)
	systemPreview(o, sysItems, false)
	if !p.Confirm("执行清理？") {
		fmt.Println("已取消，未改动任何文件")
		return
	}
	rep := clean.Execute(cfg, homeItems, true, o)
	recordClean(rep.Done)
	if err := manifest.RecordMoves(rep.LocalTrash); err != nil {
		fmt.Fprintln(os.Stderr, "写入 manifest 失败："+err.Error())
	}
	if len(sysItems) > 0 {
		if err := systemApply(sysItems, false, o); err != nil {
			fmt.Println(o.Red("错误：") + err.Error())
		}
	}
	if rep.Trashed > 0 && fsutil.TrashSize() > 0 {
		if p.Confirm("清空回收站？") {
			if err := fsutil.EmptyTrash(); err != nil {
				fmt.Println(o.Red("清空失败：") + err.Error())
			} else {
				fmt.Println(o.Green("回收站已清空"))
			}
		}
	}
}

func DevMenu(cfg config.Config, o *output.Out) {
	p := tui.New(os.Stdin, os.Stdout)
	roots := cfg.ExpandDevRoots()
	defRoot := ""
	if len(roots) > 0 {
		defRoot = roots[0]
	} else {
		defRoot = "~/dev"
	}
	root, ok := p.Text("项目根目录", defRoot)
	if !ok {
		return
	}
	ageRaw, ok := p.Text("只处理多少天没改动的（d/w/m/y）", "90d")
	if !ok {
		return
	}
	depthRaw, ok := p.Text("最大扫描深度", "8")
	if !ok {
		return
	}
	age, err := devscan.ParseAge(ageRaw)
	if err != nil {
		fmt.Println(o.Red("参数错误：") + err.Error())
		return
	}
	depth, err := strconv.Atoi(depthRaw)
	if err != nil || depth <= 0 {
		fmt.Println(o.Red("参数错误：") + "深度必须是正整数")
		return
	}

	opts := devscan.Options{
		Root:         output.Expand(root),
		OlderThan:    age,
		HasOlderThan: true,
		MaxDepth:     depth,
		NoFooter:     true,
	}
	devscan.Execute(cfg, opts, o)
	if !p.Confirm("删除这些构建目录？") {
		fmt.Println("已取消，未改动任何文件")
		return
	}
	opts.Apply = true
	opts.NoFooter = false
	devscan.Execute(cfg, opts, o)
}

func DupesMenu(o *output.Out) {
	p := tui.New(os.Stdin, os.Stdout)
	root, ok := p.Text("查找范围", "~/")
	if !ok {
		return
	}
	sizeRaw, ok := p.Text("最小文件大小（MB）", "10")
	if !ok {
		return
	}
	size, err := strconv.ParseUint(sizeRaw, 10, 64)
	if err != nil {
		fmt.Println(o.Red("参数错误：") + "大小必须是整数")
		return
	}
	ki, ok := p.Choose("保留哪一份", []tui.Option{
		{Label: "最新的", Hint: "按修改时间，保留最新"},
		{Label: "最早的", Hint: "按修改时间，保留最早"},
		{Label: "路径最浅的", Hint: "目录层级最少，同层取路径最短"},
	})
	if !ok {
		return
	}
	rule := []dupes.KeepRule{dupes.KeepNewest, dupes.KeepOldest, dupes.KeepShortestPath}[ki]

	opts := dupes.Options{
		Root:     output.Expand(root),
		MinBytes: size * 1024 * 1024,
		Keep:     rule,
		NoFooter: true,
	}
	dupes.Execute(opts, o)
	if !p.Confirm("把重复项移到回收站？") {
		fmt.Println("已取消，未改动任何文件")
		return
	}
	opts.Apply = true
	opts.NoFooter = false
	dupes.Execute(opts, o)
}

func UndoMenu(o *output.Out) {
	p := tui.New(os.Stdin, os.Stdout)
	entries, err := manifest.Load()
	if err != nil {
		fmt.Println(o.Red("读取 manifest 失败：") + err.Error())
		return
	}
	moves := 0
	for _, e := range entries {
		if e.Kind == "move" {
			moves++
		}
	}
	if moves == 0 {
		fmt.Println(o.Dim("没有可回滚的移动记录"))
		return
	}
	manifest.Undo(false, o)
	if !p.Confirm("执行回滚？") {
		fmt.Println("已取消，未改动任何文件")
		return
	}
	if _, err := manifest.Undo(true, o); err != nil {
		fmt.Println(o.Red("回滚失败：") + err.Error())
	}
}

type categoryStat struct {
	name  string
	bytes uint64
	count int
}

func categoryLabel(name string) string {
	switch name {
	case "package-cache":
		return "包管理器缓存"
	case "language-cache":
		return "语言工具链缓存"
	case "editor-cache":
		return "编辑器与浏览器缓存"
	case "build-artifacts":
		return "构建产物"
	case "old-versions":
		return "旧版本安装包"
	case "trash":
		return "回收站"
	case "system-package-cache":
		return "系统包缓存"
	case "aur-build-cache":
		return "AUR 构建目录"
	default:
		return name
	}
}

func categories(items []config.Item) []categoryStat {
	var out []categoryStat
	idx := map[string]int{}
	for _, it := range items {
		i, ok := idx[it.Category]
		if !ok {
			idx[it.Category] = len(out)
			out = append(out, categoryStat{name: it.Category})
			i = len(out) - 1
		}
		out[i].bytes += it.Bytes
		out[i].count++
	}
	return out
}

func filterCategory(items []config.Item, want map[string]bool) []config.Item {
	var out []config.Item
	for _, it := range items {
		if want[it.Category] {
			out = append(out, it)
		}
	}
	return out
}

func cleanableBytes(items []config.Item) uint64 {
	var n uint64
	for _, it := range items {
		if it.Action == "remove" {
			n += it.Bytes
		}
	}
	return n
}

func recordClean(items []config.Item) {
	var rows []struct {
		Path  string
		Bytes uint64
	}
	for _, it := range items {
		rows = append(rows, struct {
			Path  string
			Bytes uint64
		}{it.Path, it.Bytes})
	}
	if err := manifest.RecordClean(rows); err != nil {
		fmt.Fprintln(os.Stderr, "写入 manifest 失败："+err.Error())
	}
}
