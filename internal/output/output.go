package output

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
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

// DisplayWidth returns the terminal cell width of s: CJK and fullwidth
// runes count as two cells, combining marks as zero.
func DisplayWidth(s string) int {
	w := 0
	for _, r := range s {
		switch {
		case r == 0:
		case r < 0x20 || (r >= 0x7f && r < 0xa0):
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200B || r == 0xFEFF:
		case isWide(r):
			w += 2
		default:
			w++
		}
	}
	return w
}

func isWide(r rune) bool {
	return r >= 0x1100 && (r <= 0x115F ||
		r == 0x2329 || r == 0x232A ||
		(r >= 0x2E80 && r <= 0xA4CF && r != 0x303F) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1F300 && r <= 0x1FAFF) ||
		(r >= 0x20000 && r <= 0x3FFFD))
}

func Table(headers []string, rows [][]string) string {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = DisplayWidth(h)
	}
	for _, r := range rows {
		for i, c := range r {
			if i < len(widths) {
				if n := DisplayWidth(c); n > widths[i] {
					widths[i] = n
				}
			}
		}
	}
	var b strings.Builder
	writeRow := func(cells []string) {
		for i, c := range cells {
			b.WriteString(c)
			pad := widths[i] - DisplayWidth(c)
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
