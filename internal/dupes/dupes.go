package dupes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"

	"github.com/sijin-xb/sweep/internal/fsutil"
	"github.com/sijin-xb/sweep/internal/manifest"
	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/protect"
)

type KeepRule string

const (
	KeepNone         KeepRule = ""
	KeepOldest       KeepRule = "oldest"
	KeepNewest       KeepRule = "newest"
	KeepShortestPath KeepRule = "shortest-path"
)

func ParseKeep(raw string) (KeepRule, error) {
	switch KeepRule(raw) {
	case KeepOldest:
		return KeepOldest, nil
	case KeepNewest:
		return KeepNewest, nil
	case KeepShortestPath:
		return KeepShortestPath, nil
	default:
		return KeepNone, fmt.Errorf("保留规则不对：%q（可用 oldest、newest、shortest-path）", raw)
	}
}

type Options struct {
	Root     string
	MinBytes uint64
	Apply    bool
	Keep     KeepRule
	NoFooter bool
	JSON     bool
}

type Group struct {
	Hash  string
	Size  uint64
	Files []FileInfo
}

type FileInfo struct {
	Path    string
	ModTime int64
}

func Find(opts Options) []Group {
	homePrefix := protect.Home() + string(filepath.Separator)
	bySize := map[uint64][]string{}
	var mu sync.Mutex
	fsutil.WalkParallel(opts.Root, func(name string) bool {
		return name == ".git" || name == "node_modules" || name == ".cache" || name == "Trash"
	}, func(path string, d os.DirEntry) {
		if strings.HasPrefix(path, homePrefix) && protect.IsProtected(path) {
			return
		}
		if d.Type()&os.ModeSymlink != 0 {
			return
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return
		}
		if uint64(info.Size()) < opts.MinBytes {
			return
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
			return
		}
		mu.Lock()
		bySize[uint64(info.Size())] = append(bySize[uint64(info.Size())], path)
		mu.Unlock()
	})

	var groups []Group
	for size, paths := range bySize {
		if len(paths) < 2 {
			continue
		}
		hashes := make([]string, len(paths))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for i, p := range paths {
			wg.Add(1)
			go func(i int, p string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if h, err := hashFile(p); err == nil {
					hashes[i] = h
				}
			}(i, p)
		}
		wg.Wait()
		byHash := map[string][]string{}
		for i, p := range paths {
			if hashes[i] != "" {
				byHash[hashes[i]] = append(byHash[hashes[i]], p)
			}
		}
		for h, files := range byHash {
			if len(files) < 2 {
				continue
			}
			sort.Strings(files)
			infos := make([]FileInfo, 0, len(files))
			for _, f := range files {
				mt := int64(0)
				if fi, err := os.Stat(f); err == nil {
					mt = fi.ModTime().UnixNano()
				}
				infos = append(infos, FileInfo{Path: f, ModTime: mt})
			}
			groups = append(groups, Group{Hash: h, Size: size, Files: infos})
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		wi := groups[i].Size * uint64(len(groups[i].Files)-1)
		wj := groups[j].Size * uint64(len(groups[j].Files)-1)
		return wi > wj
	})
	return groups
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func ChooseKeeper(files []FileInfo, rule KeepRule) (int, bool) {
	if len(files) == 0 {
		return 0, false
	}
	best := 0
	switch rule {
	case KeepOldest:
		for i := 1; i < len(files); i++ {
			if files[i].ModTime < files[best].ModTime {
				best = i
			}
		}
	case KeepNewest:
		for i := 1; i < len(files); i++ {
			if files[i].ModTime > files[best].ModTime {
				best = i
			}
		}
	case KeepShortestPath:
		bestLen := len(files[0].Path)
		bestDepth := strings.Count(files[0].Path, string(filepath.Separator))
		for i := 1; i < len(files); i++ {
			l := len(files[i].Path)
			d := strings.Count(files[i].Path, string(filepath.Separator))
			if d < bestDepth || (d == bestDepth && l < bestLen) {
				best = i
				bestLen = l
				bestDepth = d
			}
		}
	default:
		return 0, false
	}
	return best, true
}

type jsonGroup struct {
	Hash  string   `json:"hash"`
	Size  uint64   `json:"size"`
	Files []string `json:"files"`
	Keep  string   `json:"keep,omitempty"`
}

func Execute(opts Options, o *output.Out) uint64 {
	home := protect.Home()
	groups := Find(opts)
	if opts.JSON {
		out := make([]jsonGroup, 0, len(groups))
		for _, g := range groups {
			files := make([]string, len(g.Files))
			for i, f := range g.Files {
				files[i] = f.Path
			}
			jg := jsonGroup{Hash: g.Hash, Size: g.Size, Files: files}
			if idx, ok := ChooseKeeper(g.Files, opts.Keep); ok {
				jg.Keep = files[idx]
			}
			out = append(out, jg)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return 0
	}
	var est uint64
	for _, g := range groups {
		est += g.Size * uint64(len(g.Files)-1)
	}

	willDelete := opts.Apply && opts.Keep != KeepNone
	if opts.Apply && opts.Keep == KeepNone {
		fmt.Println(o.Yellow("--apply 需要同时指定 --keep oldest|newest|shortest-path"))
		fmt.Println(o.Dim("只输出报告，未改动任何文件"))
	}

	var before uint64
	if willDelete {
		if n, err := fsutil.DfUsed(home); err == nil {
			before = n
		}
	}

	var trashed uint64
	var localMoves [][2]string
	for _, g := range groups {
		fmt.Printf("%s %s x%d\n", o.Bold(g.Hash[:12]), output.Human(g.Size), len(g.Files))
		keepIdx, hasKeep := ChooseKeeper(g.Files, opts.Keep)
		if !hasKeep {
			keepIdx = 0
		}
		keepLabel := o.Green("保留")
		if !hasKeep {
			keepLabel = o.Green("保留") + o.Dim("（未指定 --keep，仅示意）")
		}
		for i, f := range g.Files {
			display := output.Shorten(f.Path, home)
			if i == keepIdx {
				fmt.Printf("  %s  %s\n", keepLabel, display)
				continue
			}
			if !willDelete {
				fmt.Printf("  %s  %s\n", o.Dim("重复"), display)
				continue
			}
			if protect.IsProtected(f.Path) {
				fmt.Printf("  %s  %s %s\n", o.Yellow("跳过"), display, o.Dim("受保护"))
				continue
			}
			moved, err := fsutil.MoveToTrash(f.Path)
			if err != nil {
				fmt.Printf("  %s  %s %v\n", o.Red("错误"), display, err)
				continue
			}
			if moved != "" {
				localMoves = append(localMoves, [2]string{f.Path, moved})
			}
			trashed += g.Size
			fmt.Printf("  %s  %s\n", o.Green("回收站"), display)
		}
	}

	if len(localMoves) > 0 {
		if err := manifest.RecordMoves(localMoves); err != nil {
			fmt.Printf("%s %v\n", o.Red("写入 manifest 失败："), err)
		}
	}

	if willDelete {
		if after, err := fsutil.DfUsed(home); err == nil {
			freed := uint64(0)
			if before > after {
				freed = before - after
			}
			fmt.Printf("\n%s %s %s %s\n", o.Bold("实际释放："), output.Human(freed), o.Dim("预估："), output.Human(trashed))
		}
		fmt.Printf("%s %s\n", o.Bold("在回收站（尚未释放）："), output.Human(trashed))
		fmt.Println(o.Dim("执行 gio trash --empty 释放"))
	} else {
		fmt.Printf("\n%s %s\n", o.Bold("预计可释放："), output.Human(est))
		if opts.NoFooter {
			return trashed
		}
		if opts.Apply {
			fmt.Println(o.Dim("未改动任何文件。重跑并加上 --keep oldest|newest|shortest-path"))
		} else {
			fmt.Println(o.Dim("仅预览，未改动任何文件。加 --apply --keep oldest|newest|shortest-path 执行"))
		}
	}
	return trashed
}
