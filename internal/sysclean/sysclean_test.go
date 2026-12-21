package sysclean

import (
	"testing"
)

func TestJournalParse(t *testing.T) {
	m := journalRe.FindStringSubmatch("Archived and active journals take up 45.4M in the file system.")
	if m == nil {
		t.Fatal("expected journal size match")
	}
	if m[2] != "M" {
		t.Fatalf("unit = %q", m[2])
	}
}
