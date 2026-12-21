package app

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sijin-xb/sweep/internal/clean"
	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/devscan"
	"github.com/sijin-xb/sweep/internal/dupes"
	"github.com/sijin-xb/sweep/internal/manifest"
	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/pkgcache"
	"github.com/sijin-xb/sweep/internal/protect"
	"github.com/sijin-xb/sweep/internal/scan"
	"github.com/sijin-xb/sweep/internal/sysclean"
)

func NewRoot() *cobra.Command {
	var noColor bool
	var root *cobra.Command
	root = &cobra.Command{
		Use:           "sweep",
		Short:         "磁盘清理，默认只读预览",
		Version:       "0.1.0",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			o := output.New(noColor)
			if !interactive() {
				return root.Help()
			}
			MainMenu(o)
			return nil
		},
	}
	root.PersistentFlags().BoolVar(&noColor, "no-color", false, "关闭彩色输出")

	root.AddCommand(
		newScan(&noColor),
		newClean(&noColor),
		newDev(&noColor),
		newDupes(&noColor),
		newUndo(&noColor),
	)
	return root
}

func loadConfig(o *output.Out) config.Config {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, o.Yellow("警告：")+err.Error()+"，改用内置默认配置")
		return config.Default()
	}
	return cfg
}

func newScan(noColor *bool) *cobra.Command {
	var asJSON bool
	var maxDepth int
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "只读扫描，按类别列出可清理项",
		RunE: func(_ *cobra.Command, _ []string) error {
			o := output.New(*noColor)
			cfg := loadConfig(o)
			res := scan.ScanWith(cfg, scan.Options{MaxDepth: maxDepth})
			res.Items = withSystem(res.Items, false)
			if asJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				if err := enc.Encode(res.Items); err != nil {
					return err
				}
				if len(res.Truncated) > 0 {
					return enc.Encode(map[string]any{"truncated": res.Truncated})
				}
				return nil
			}
			scan.PrintItems(o, res.Items)
			scan.PrintTruncated(o, res.Truncated, maxDepth)
			scan.Hints(o, protect.Home())
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	cmd.Flags().IntVar(&maxDepth, "max-depth", 8, "每个项目根下的最大扫描深度")
	return cmd
}

// withSystem appends system-level items (pacman cache, AUR clones, coredumps,
// journal) and re-sorts by size.
func withSystem(items []config.Item, all bool) []config.Item {
	items = append(items, pkgcache.Items(all)...)
	items = append(items, sysclean.Items()...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Bytes > items[j].Bytes })
	return items
}

func isSystemCategory(cat string) bool {
	return cat == "system-package-cache" || cat == "system-maintenance"
}

// gatherItems scans home and system, optionally filtered to one category.
func gatherItems(cfg config.Config, category string, all bool) []config.Item {
	items := withSystem(scan.Scan(cfg), all)
	if category == "" {
		return items
	}
	out := items[:0]
	for _, it := range items {
		if it.Category == category {
			out = append(out, it)
		}
	}
	return out
}

func validCategory(name string) bool {
	if scan.ValidCategory(name) {
		return true
	}
	for _, c := range pkgcache.Categories() {
		if c == name {
			return true
		}
	}
	for _, c := range sysclean.Categories() {
		if c == name {
			return true
		}
	}
	return false
}

func newClean(noColor *bool) *cobra.Command {
	var apply bool
	var category string
	var all bool
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "按类别清理；不带参数时进入交互菜单",
		RunE: func(_ *cobra.Command, _ []string) error {
			o := output.New(*noColor)
			cfg := loadConfig(o)
			if category != "" && !validCategory(category) {
				all := append(scan.Categories(), pkgcache.Categories()...)
				all = append(all, sysclean.Categories()...)
				return fmt.Errorf("未知类别：%s（可用：%s）", category, strings.Join(all, "、"))
			}
			if !apply && category == "" && interactive() {
				CleanMenu(cfg, o)
				return nil
			}
			items := gatherItems(cfg, category, all)
			homeItems, sysItems := splitItems(items)
			if len(sysItems) > 0 && !apply {
				systemPreview(o, sysItems, all)
			}
			rep := clean.Execute(cfg, homeItems, apply, o)
			if len(sysItems) > 0 && apply {
				if err := systemApply(sysItems, all, o); err != nil {
					return err
				}
			}
			if apply {
				var rows []struct {
					Path  string
					Bytes uint64
				}
				for _, it := range rep.Done {
					rows = append(rows, struct {
						Path  string
						Bytes uint64
					}{it.Path, it.Bytes})
				}
				if err := manifest.RecordClean(rows); err != nil {
					fmt.Fprintln(os.Stderr, o.Red("错误：")+err.Error())
				}
				if err := manifest.RecordMoves(rep.LocalTrash); err != nil {
					fmt.Fprintln(os.Stderr, o.Red("错误：")+err.Error())
				}
			}
			if len(rep.Errors) > 0 {
				for _, e := range rep.Errors {
					fmt.Fprintln(os.Stderr, o.Red("错误：")+e)
				}
				return fmt.Errorf("共 %d 个错误", len(rep.Errors))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "实际执行")
	cmd.Flags().StringVar(&category, "category", "", "只清理指定类别")
	cmd.Flags().BoolVar(&all, "all", false, "清空全部 pacman 包缓存（等价 pacman -Scc，默认只清旧包）")
	return cmd
}

func splitItems(items []config.Item) (home, sys []config.Item) {
	for _, it := range items {
		if isSystemCategory(it.Category) {
			sys = append(sys, it)
		} else {
			home = append(home, it)
		}
	}
	return home, sys
}

func hasCategory(items []config.Item, cat string) bool {
	for _, it := range items {
		if it.Category == cat {
			return true
		}
	}
	return false
}

// systemPreview prints the root-requiring part of clean in preview mode.
func systemPreview(o *output.Out, items []config.Item, all bool) {
	home := protect.Home()
	for _, it := range items {
		label := "系统包缓存"
		if it.Category == "system-maintenance" {
			label = "系统维护"
		}
		fmt.Printf("%s %s %s %s\n", o.Dim("预览"), label, output.Shorten(it.Path, home), output.Human(it.Bytes))
	}
	if hasCategory(items, "system-package-cache") {
		fmt.Println(o.Dim("系统项需要 root：加 --apply 执行（会调用 sudo）"))
	}
}

// systemApply runs the root-requiring clean steps: paccache, coredumps, journal.
func systemApply(items []config.Item, all bool, o *output.Out) error {
	if hasCategory(items, "system-package-cache") {
		if !pkgcache.HasPaccache() {
			return fmt.Errorf("未找到 paccache，请先安装 pacman-contrib")
		}
		plan, err := pkgcache.Preview(all)
		if err != nil {
			return err
		}
		if plan.Candidates > 0 {
			if err := pkgcache.Apply(all, interactive(), o); err != nil {
				return err
			}
			fmt.Printf("%s %s（%d 个包）\n", o.Green("已清理包缓存"), output.Human(plan.Bytes), plan.Candidates)
		}
	}
	if hasCategory(items, "system-maintenance") {
		maint := sysclean.Scan()
		if maint.CoredumpBytes > 0 {
			if err := sysclean.CleanCoredumps(); err != nil {
				return err
			}
			fmt.Printf("%s %s（%d 个文件）\n", o.Green("已清理 coredump"), output.Human(maint.CoredumpBytes), maint.CoredumpFiles)
		}
		if maint.JournalBytes > 100<<20 {
			if err := sysclean.VacuumJournal(); err != nil {
				return err
			}
			fmt.Printf("%s %s\n", o.Green("journal 已压缩到"), sysclean.JournalLimit)
		}
	}
	return nil
}

func newDev(noColor *bool) *cobra.Command {
	var olderThan string
	var apply bool
	var maxDepth int
	cmd := &cobra.Command{
		Use:   "dev [root]",
		Short: "扫描指定目录下的构建产物",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o := output.New(*noColor)
			cfg := loadConfig(o)
			if len(args) == 0 && !cmd.Flags().Changed("older-than") && !apply && !cmd.Flags().Changed("max-depth") && interactive() {
				DevMenu(cfg, o)
				return nil
			}
			root := ""
			if len(args) == 1 {
				root = args[0]
			}
			opts := devscan.Options{
				Apply:    apply,
				MaxDepth: maxDepth,
			}
			if root != "" {
				opts.Root = output.Expand(root)
			} else {
				opts.Roots = cfg.ExpandDevRoots()
			}
			if olderThan != "" {
				d, err := devscan.ParseAge(olderThan)
				if err != nil {
					return err
				}
				opts.OlderThan = d
				opts.HasOlderThan = true
			}
			devscan.Execute(cfg, opts, o)
			return nil
		},
	}
	cmd.Flags().StringVar(&olderThan, "older-than", "", "只处理超过该时长未改动的，如 90d、2w、6m")
	cmd.Flags().BoolVar(&apply, "apply", false, "实际执行")
	cmd.Flags().IntVar(&maxDepth, "max-depth", 8, "根目录下的最大扫描深度")
	return cmd
}

func newDupes(noColor *bool) *cobra.Command {
	var minSize uint64
	var apply bool
	var keep string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "dupes [root]",
		Short: "按内容哈希查找重复文件",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o := output.New(*noColor)
			if len(args) == 0 && !apply && !cmd.Flags().Changed("min-size") && !cmd.Flags().Changed("keep") && !asJSON && interactive() {
				DupesMenu(o)
				return nil
			}
			root := "~/"
			if len(args) == 1 {
				root = args[0]
			}
			opts := dupes.Options{
				Root:     output.Expand(root),
				MinBytes: minSize * 1024 * 1024,
				Apply:    apply,
				JSON:     asJSON,
			}
			if keep != "" {
				rule, err := dupes.ParseKeep(keep)
				if err != nil {
					return err
				}
				opts.Keep = rule
			}
			dupes.Execute(opts, o)
			return nil
		},
	}
	cmd.Flags().Uint64Var(&minSize, "min-size", 10, "最小文件大小（MB）")
	cmd.Flags().BoolVar(&apply, "apply", false, "实际执行（必须同时给 --keep）")
	cmd.Flags().StringVar(&keep, "keep", "", "保留哪一份：oldest | newest | shortest-path")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON（只读）")
	return cmd
}

func newUndo(noColor *bool) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:   "undo",
		Short: "按 manifest 回滚记录的移动",
		RunE: func(_ *cobra.Command, _ []string) error {
			o := output.New(*noColor)
			if !apply && interactive() {
				UndoMenu(o)
				return nil
			}
			_, err := manifest.Undo(apply, o)
			return err
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "实际执行")
	return cmd
}
