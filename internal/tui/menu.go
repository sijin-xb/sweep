package tui

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Option struct {
	Label string
	Hint  string
}

type Prompt struct {
	in  *bufio.Reader
	out io.Writer
}

func New(in io.Reader, out io.Writer) *Prompt {
	return &Prompt{in: bufio.NewReader(in), out: out}
}

func (p *Prompt) readLine() (string, bool) {
	s, err := p.in.ReadString('\n')
	s = strings.TrimSpace(s)
	if err != nil && s == "" {
		return "", false
	}
	return s, true
}

func (p *Prompt) render(title string, options []Option) {
	fmt.Fprintf(p.out, "\n%s\n", title)
	for i, opt := range options {
		if opt.Hint != "" {
			fmt.Fprintf(p.out, "  %d) %s  %s\n", i+1, opt.Label, opt.Hint)
			continue
		}
		fmt.Fprintf(p.out, "  %d) %s\n", i+1, opt.Label)
	}
}

func (p *Prompt) Choose(title string, options []Option) (int, bool) {
	for {
		p.render(title, options)
		fmt.Fprintf(p.out, "输入序号 [1-%d]，q 退出: ", len(options))
		s, ok := p.readLine()
		if !ok {
			fmt.Fprintln(p.out)
			return 0, false
		}
		if s == "q" || s == "Q" {
			return 0, false
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > len(options) {
			fmt.Fprintln(p.out, "输入无效，重试")
			continue
		}
		return n - 1, true
	}
}

func (p *Prompt) ChooseMany(title string, options []Option) ([]int, bool) {
	for {
		p.render(title, options)
		fmt.Fprintf(p.out, "输入序号，多个用逗号分隔（如 1,3），a 全选，q 退出: ")
		s, ok := p.readLine()
		if !ok {
			fmt.Fprintln(p.out)
			return nil, false
		}
		switch strings.ToLower(s) {
		case "q":
			return nil, false
		case "a":
			all := make([]int, len(options))
			for i := range all {
				all[i] = i
			}
			return all, true
		}
		picked := map[int]bool{}
		bad := false
		for part := range strings.SplitSeq(s, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			n, err := strconv.Atoi(part)
			if err != nil || n < 1 || n > len(options) {
				bad = true
				break
			}
			picked[n-1] = true
		}
		if bad || len(picked) == 0 {
			fmt.Fprintln(p.out, "输入无效，重试")
			continue
		}
		var out []int
		for i := range options {
			if picked[i] {
				out = append(out, i)
			}
		}
		return out, true
	}
}

func (p *Prompt) Text(question, def string) (string, bool) {
	if def != "" {
		fmt.Fprintf(p.out, "%s [%s]: ", question, def)
	} else {
		fmt.Fprintf(p.out, "%s: ", question)
	}
	s, ok := p.readLine()
	if !ok {
		fmt.Fprintln(p.out)
		return "", false
	}
	if s == "" {
		s = def
	}
	return s, true
}

func (p *Prompt) Confirm(question string) bool {
	fmt.Fprintf(p.out, "%s [y/N]: ", question)
	s, ok := p.readLine()
	if !ok {
		fmt.Fprintln(p.out)
		return false
	}
	s = strings.ToLower(s)
	return s == "y" || s == "yes"
}
