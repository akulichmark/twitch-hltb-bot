package query

import "testing"

func TestFindBestTitleMatch(t *testing.T) {
	candidates := []string{"Balatro", "Elden Ring", "God of War", "Dark Souls III"}

	got, ok := FindBestTitleMatch("blatro", candidates)
	if !ok || got != "Balatro" {
		t.Fatalf("blatro: got %q ok=%v", got, ok)
	}

	got, ok = FindBestTitleMatch("eldenring", candidates)
	if !ok || got != "Elden Ring" {
		t.Fatalf("eldenring: got %q ok=%v", got, ok)
	}

	got, ok = FindBestTitleMatch("godofwar", candidates)
	if !ok || got != "God of War" {
		t.Fatalf("godofwar: got %q ok=%v", got, ok)
	}

	if _, ok := FindBestTitleMatch("asdfg", candidates); ok {
		t.Fatal("garbage should not match")
	}
	if _, ok := FindBestTitleMatch("ds2", candidates); ok {
		t.Fatal("short queries should not be fuzzy-matched")
	}

	sequels := []string{"FINAL FANTASY VII", "FINAL FANTASY V", "Resident Evil 2"}
	if _, ok := FindBestTitleMatch("Final Fantasy VIII", sequels); ok {
		t.Fatal("Final Fantasy VIII should not match another numbered part")
	}
	if _, ok := FindBestTitleMatch("Final Fantasy XVI", sequels); ok {
		t.Fatal("Final Fantasy XVI should not match another numbered part")
	}
}
