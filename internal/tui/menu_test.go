package tui

import (
	"strings"
	"testing"
)

func TestChooseManyParses(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"1,3\n", []int{0, 2}},
		{"2\n", []int{1}},
		{"a\n", []int{0, 1, 2}},
		{"3, 1\n", []int{0, 2}},
	}
	opts := []Option{{Label: "a"}, {Label: "b"}, {Label: "c"}}
	for _, c := range cases {
		p := New(strings.NewReader(c.in), &strings.Builder{})
		got, ok := p.ChooseMany("t", opts)
		if !ok {
			t.Fatalf("%q: expected ok", c.in)
		}
		if len(got) != len(c.want) {
			t.Fatalf("%q: got %v want %v", c.in, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%q: got %v want %v", c.in, got, c.want)
			}
		}
	}
}

func TestChooseManyRejectsBadInput(t *testing.T) {
	opts := []Option{{Label: "a"}, {Label: "b"}}
	p := New(strings.NewReader("9\n0\nq\n"), &strings.Builder{})
	if _, ok := p.ChooseMany("t", opts); ok {
		t.Fatal("bad input must not be accepted")
	}
}

func TestTextUsesDefault(t *testing.T) {
	p := New(strings.NewReader("\n"), &strings.Builder{})
	got, ok := p.Text("q", "def")
	if !ok || got != "def" {
		t.Fatalf("got %q ok=%v", got, ok)
	}
}

func TestConfirm(t *testing.T) {
	for in, want := range map[string]bool{"y\n": true, "yes\n": true, "\n": false, "n\n": false} {
		p := New(strings.NewReader(in), &strings.Builder{})
		if got := p.Confirm("?"); got != want {
			t.Fatalf("%q: got %v want %v", in, got, want)
		}
	}
}
