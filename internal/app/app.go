package app

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/sijin-xb/sweep/internal/clean"
	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/devscan"
	"github.com/sijin-xb/sweep/internal/dupes"
	"github.com/sijin-xb/sweep/internal/manifest"
	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/protect"
	"github.com/sijin-xb/sweep/internal/scan"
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

func newClean(noColor *bool) *cobra.Command {
	var apply bool
	var category string
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "按类别清理；不带参数时进入交互菜单",
		RunE: func(_ *cobra.Command, _ []string) error {
			o := output.New(*noColor)
			cfg := loadConfig(o)
			if !apply && category == "" && interactive() {
				CleanMenu(cfg, o)
				return nil
			}
			items := scan.Scan(cfg)
			if category != "" {
				filtered := items[:0]
				for _, it := range items {
					if it.Category == category {
						filtered = append(filtered, it)
					}
				}
				items = filtered
			}
			rep := clean.Execute(cfg, items, apply, o)
			if apply {
				var rows []struct {
					Path  string
					Bytes uint64
				}
				for _, it := range items {
					if it.Action == "skip" || it.Action == "review" || it.Action == "empty-manually" {
						continue
					}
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
	return cmd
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
	cmd := &cobra.Command{
		Use:   "dupes [root]",
		Short: "按内容哈希查找重复文件",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o := output.New(*noColor)
			if len(args) == 0 && !apply && !cmd.Flags().Changed("min-size") && !cmd.Flags().Changed("keep") && interactive() {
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
