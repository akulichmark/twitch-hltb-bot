package hltb

import (
	"strings"
	"testing"
)

func TestSearchEldenRing(t *testing.T) {
	match, found, err := New().Search("Elden Ring", 0.45)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("Elden Ring not found")
	}
	if !strings.Contains(strings.ToLower(match.Name), "elden ring") {
		t.Fatalf("unexpected match: %+v", match)
	}
	if !match.HasTime || match.Hours <= 0 {
		t.Fatalf("expected main story time, got %+v", match)
	}
}
