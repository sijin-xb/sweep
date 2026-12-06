package output

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

const ioctlReadTermios = 0x5401

type Out struct {
	Color bool
}

func New(noColor bool) *Out {
	return &Out{Color: !noColor && IsTerminal(os.Stdout.Fd()) && os.Getenv("NO_COLOR") == ""}
}

func IsTerminal(fd uintptr) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, fd, ioctlReadTermios,
		uintptr(unsafe.Pointer(&t)), 0, 0, 0)
	return errno == 0
}

func (o *Out) wrap(code, s string) string {
	if o.Color {
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	return s
}

func (o *Out) Bold(s string) string   { return o.wrap("1", s) }
func (o *Out) Dim(s string) string    { return o.wrap("2", s) }
func (o *Out) Green(s string) string  { return o.wrap("32", s) }
func (o *Out) Yellow(s string) string { return o.wrap("33", s) }
func (o *Out) Red(s string) string    { return o.wrap("31", s) }

func Human(bytes uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	v := float64(bytes)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", bytes)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func Shorten(path, home string) string {
	if rel, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return "~/" + rel
	}
	return path
}

func Expand(raw string) string {
	if strings.HasPrefix(raw, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, raw[2:])
		}
	}
	return raw
}

func Table(headers []string, rows [][]string) string {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, r := range rows {
		for i, c := range r {
			if i < len(widths) {
				if n := utf8.RuneCountInString(c); n > widths[i] {
					widths[i] = n
				}
			}
		}
	}
	var b strings.Builder
	writeRow := func(cells []string) {
		for i, c := range cells {
			b.WriteString(c)
			pad := widths[i] - utf8.RuneCountInString(c)
			if pad > 0 {
				b.WriteString(strings.Repeat(" ", pad))
			}
			if i+1 < len(cells) {
				b.WriteString("  ")
			}
		}
		b.WriteByte('\n')
	}
	writeRow(headers)
	seps := make([]string, len(widths))
	for i, w := range widths {
		seps[i] = strings.Repeat("-", w)
	}
	b.WriteString(strings.Join(seps, "  "))
	b.WriteByte('\n')
	for _, r := range rows {
		writeRow(r)
	}
	return b.String()
}
