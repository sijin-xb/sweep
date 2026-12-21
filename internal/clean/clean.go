package clean

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sijin-xb/sweep/internal/config"
	"github.com/sijin-xb/sweep/internal/fsutil"
	"github.com/sijin-xb/sweep/internal/gitguard"
	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/protect"
)

type Report struct {
	Removed    uint64
	Skipped    uint64
	Trashed    uint64
	Planned    uint64
	Actual     *uint64
	Errors     []string
	LocalTrash [][2]string
	Done       []config.Item
}

func Execute(cfg config.Config, items []config.Item, apply bool, o *output.Out) Report {
	return run(cfg, items, apply, true, o)
}

func Preview(cfg config.Config, items []config.Item, o *output.Out) Report {
	return run(cfg, items, false, false, o)
}

func run(cfg config.Config, items []config.Item, apply, footer bool, o *output.Out) Report {
	home := protect.Home()
	var rep Report

	var before uint64
	if apply {
		if n, err := fsutil.DfUsed(home); err == nil {
			before = n
		}
	}

	for _, item := range items {
		p := item.Path
		display := output.Shorten(p, home)

		switch item.Action {
		case "skip":
			rep.Skipped += item.Bytes
			fmt.Printf("%s %s %s\n", o.Yellow("跳过"), display, o.Dim(item.Note))
			continue
		case "empty-manually":
			rep.Skipped += item.Bytes
			fmt.Printf("%s %s %s\n", o.Dim("待清空"), display, o.Dim("执行 gio trash --empty 后释放"))
			continue
		case "review":
			rep.Skipped += item.Bytes
			fmt.Printf("%s %s %s\n", o.Yellow("待确认"), display, o.Dim("中风险，不自动删除"))
			continue
		}

		if err := protect.Check(p); err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			continue
		}
		if cfg.IsWhitelisted(p) || cfg.IsExtraProtected(p) {
			rep.Skipped += item.Bytes
			continue
		}
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		if item.Category == "build-artifacts" {
			if safe, why := gitguard.SafeToClean(p); !safe {
				rep.Skipped += item.Bytes
				fmt.Printf("%s %s %s\n", o.Yellow("跳过"), display, why)
				continue
			}
		}

		rep.Planned += item.Bytes
		if !apply {
			fmt.Printf("%s %s %s\n", o.Dim("预览"), display, output.Human(item.Bytes))
			continue
		}

		useTrash := cfg.Trash && item.Category != "build-artifacts"
		var err error
		var localTrash string
		if useTrash {
			localTrash, err = fsutil.MoveToTrash(p)
		} else {
			err = fsutil.RemoveTree(p)
		}
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %v", p, err))
			continue
		}
		rep.Done = append(rep.Done, item)
		if localTrash != "" {
			rep.LocalTrash = append(rep.LocalTrash, [2]string{p, localTrash})
		}
		if useTrash {
			rep.Trashed += item.Bytes
			fmt.Printf("%s %s\n", o.Green("回收站"), display)
		} else {
			rep.Removed += item.Bytes
			fmt.Printf("%s %s\n", o.Green("已删除"), display)
		}
	}

	if apply {
		if after, err := fsutil.DfUsed(home); err == nil {
			freed := uint64(0)
			if before > after {
				freed = before - after
			}
			rep.Actual = &freed
			fmt.Printf("\n%s %s %s %s\n", o.Bold("实际释放："), output.Human(freed), o.Dim("预估："), output.Human(rep.Planned))
			if freed < rep.Planned {
				fmt.Println(o.Dim("实际低于预估。btrfs 上快照或 reflink 可能占用已释放的块，du 也会重复计算共享块"))
			}
		}
		if rep.Trashed > 0 {
			fmt.Printf("%s %s %s\n", o.Bold("在回收站（尚未释放）："), output.Human(rep.Trashed), o.Dim("执行 gio trash --empty 释放"))
		}
	} else {
		fmt.Printf("\n%s %s\n", o.Bold("预计可释放："), output.Human(rep.Planned))
		if footer {
			fmt.Println(o.Dim("仅预览，未改动任何文件。加 --apply 执行"))
		}
	}

	return rep
}

func DeleteEmptyDir(path string) (bool, error) {
	fi, err := os.Stat(path)
	if err != nil || !fi.IsDir() {
		return false, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 0 {
		return false, nil
	}
	if err := protect.Check(path); err != nil {
		return false, err
	}
	return true, os.Remove(path)
}

func Rel(path string) string {
	return filepath.Clean(path)
}
