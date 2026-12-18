package query

import "testing"

func TestParseYear(t *testing.T) {
	got := Parse("Resident Evil 2 (1998)")
	if got.Clean != "Resident Evil 2" || got.Year != 1998 {
		t.Fatalf("got %+v", got)
	}
}
