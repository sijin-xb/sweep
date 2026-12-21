package output

import (
	"strings"
	"testing"
)

func TestHuman(t *testing.T) {
	cases := map[uint64]string{
		0:                      "0 B",
		512:                    "512 B",
		1024:                   "1.0 KiB",
		1024 * 1024:            "1.0 MiB",
		1536 * 1024:            "1.5 MiB",
		3 * 1024 * 1024 * 1024: "3.0 GiB",
	}
	for in, want := range cases {
		if got := Human(in); got != want {
			t.Fatalf("Human(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestTableAlignment(t *testing.T) {
	got := Table([]string{"a", "bb"}, [][]string{{"xxx", "y"}, {"z", "wwww"}})
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected header, sep, 2 rows; got %d lines", len(lines))
	}
	if !strings.HasPrefix(lines[0], "a  ") {
		t.Fatalf("header misaligned: %q", lines[0])
	}
}

func TestShorten(t *testing.T) {
	if got := Shorten("/home/u/dev/x", "/home/u"); got != "~/dev/x" {
		t.Fatalf("got %q", got)
	}
	if got := Shorten("/etc/x", "/home/u"); got != "/etc/x" {
		t.Fatalf("got %q", got)
	}
}

func TestNoColorWhenRequested(t *testing.T) {
	o := New(true)
	if o.Color {
		t.Fatal("--no-color must disable color")
	}
	if o.Bold("x") != "x" {
		t.Fatal("no-color output must be plain")
	}
}

func TestTableAlignmentWideRunes(t *testing.T) {
	got := Table([]string{"类别", "路径"}, [][]string{{"缓存", "~/x"}, {"build-artifacts", "~/y"}})
	lines := strings.Split(strings.TrimSpace(got), "\n")
	// “类别”(4 cells) 列宽取 build-artifacts 的 15；第二列从同一列开始。
	idx0 := strings.Index(lines[2], "缓存")
	idx1 := strings.Index(lines[3], "build-artifacts")
	if idx0 != 0 || idx1 != 0 {
		t.Fatalf("first column should start at 0: %q / %q", lines[2], lines[3])
	}
	c2 := DisplayWidth(lines[2][:strings.Index(lines[2], "~/x")])
	c3 := DisplayWidth(lines[3][:strings.Index(lines[3], "~/y")])
	if c2 != c3 {
		t.Fatalf("second column misaligned (%d vs %d):\n%s", c2, c3, got)
	}
}
