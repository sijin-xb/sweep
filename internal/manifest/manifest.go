package manifest

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sijin-xb/sweep/internal/output"
	"github.com/sijin-xb/sweep/internal/protect"
)

type Entry struct {
	Kind     string
	Original string
	Current  string
	Note     string
}

func Path() string {
	return filepath.Join(protect.Home(), ".local", "share", "sweep", "manifest.tsv")
}

func Append(e Entry) error {
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s\t%s\t%s\t%s\n", e.Kind, e.Original, e.Current, e.Note)
	return err
}

func Load() ([]Entry, error) {
	f, err := os.Open(Path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\t")
		if len(parts) < 3 {
			continue
		}
		e := Entry{Kind: parts[0], Original: parts[1], Current: parts[2]}
		if len(parts) > 3 {
			e.Note = parts[3]
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

func Undo(apply bool, o *output.Out) (int, error) {
	entries, err := Load()
	if err != nil {
		return 0, err
	}
	var moves []Entry
	for _, e := range entries {
		if e.Kind == "move" {
			moves = append(moves, e)
		}
	}
	if len(moves) == 0 {
		fmt.Println(o.Dim("没有可回滚的移动记录"))
		return 0, nil
	}
	restored := 0
	for i := len(moves) - 1; i >= 0; i-- {
		e := moves[i]
		if _, err := os.Lstat(e.Current); err != nil {
			fmt.Printf("%s %s\n", o.Yellow("缺失"), e.Current)
			continue
		}
		if _, err := os.Lstat(e.Original); err == nil {
			fmt.Printf("%s %s\n", o.Yellow("冲突"), e.Original)
			continue
		}
		if !apply {
			fmt.Printf("%s %s -> %s\n", o.Dim("将恢复"), e.Current, e.Original)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(e.Original), 0o755); err != nil {
			fmt.Printf("%s %s %v\n", o.Red("错误"), e.Original, err)
			continue
		}
		if err := os.Rename(e.Current, e.Original); err != nil {
			fmt.Printf("%s %s %v\n", o.Red("错误"), e.Original, err)
			continue
		}
		restored++
		fmt.Printf("%s %s\n", o.Green("已恢复"), e.Original)
	}
	if apply {
		fmt.Printf("\n%s %d\n", o.Bold("已恢复："), restored)
	} else {
		fmt.Println(o.Dim("仅预览，未改动任何文件。加 --apply 执行"))
	}
	return restored, nil
}

func RecordMoves(moves [][2]string) error {
	for _, m := range moves {
		if err := Append(Entry{Kind: "move", Original: m[0], Current: m[1]}); err != nil {
			return err
		}
	}
	return nil
}

func RecordClean(items []struct {
	Path  string
	Bytes uint64
}) error {
	for _, it := range items {
		if err := Append(Entry{Kind: "clean", Original: it.Path, Current: output.Human(it.Bytes)}); err != nil {
			return err
		}
	}
	return nil
}
