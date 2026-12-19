package lookup

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"twitch-hltb-bot/internal/cache"
	"twitch-hltb-bot/internal/config"
)

func testLookup(t *testing.T) *Service {
	t.Helper()
	cfg := config.Load()
	cfg.CacheFile = filepath.Join(t.TempDir(), "cache.db")
	svc, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

func TestIgnoredCategory(t *testing.T) {
	svc := testLookup(t)
	if got := svc.Message("509658", "Just Chatting"); got != NotFoundReply {
		t.Fatalf("got %q", got)
	}
}

func TestGarbageQuerySkipped(t *testing.T) {
	svc := testLookup(t)
	if got := svc.Message("", "12345"); got != NotFoundReply {
		t.Fatalf("got %q", got)
	}
	if got := svc.Message("", "???"); got != NotFoundReply {
		t.Fatalf("got %q", got)
	}
	if got := svc.Message("", "a"); got != NotFoundReply {
		t.Fatalf("got %q", got)
	}
}

func TestLookupHasNoHLTBLink(t *testing.T) {
	svc := testLookup(t)
	got := svc.Message("", "Elden Ring")
	if strings.Contains(got, "http") || strings.Contains(strings.ToLower(got), "howlongtobeat") {
		t.Fatalf("reply still contains a link: %q", got)
	}
	if !strings.Contains(got, "Elden Ring") {
		t.Fatalf("unexpected reply: %q", got)
	}
}

func TestLookupResidentEvil21998(t *testing.T) {
	svc := testLookup(t)
	got := svc.Message("", "Resident Evil 2 (1998)")
	if got == NotFoundReply {
		t.Fatal("Resident Evil 2 (1998) should be found")
	}
	if !strings.Contains(got, "Resident Evil 2") {
		t.Fatalf("unexpected reply: %q", got)
	}
	if !strings.Contains(got, "Main Story") {
		t.Fatalf("reply should mention Main Story: %q", got)
	}
}

func TestLookupPrefersHLTBHours(t *testing.T) {
	svc := testLookup(t)
	got := svc.Message("", "Hollow Knight")
	if !strings.Contains(got, "Hollow Knight") {
		t.Fatalf("unexpected reply: %q", got)
	}
	if strings.Contains(got, "37") {
		t.Fatalf("still using IGDB hours: %q", got)
	}
}

func TestLookupCorrectsTypoAndCompactTitle(t *testing.T) {
	svc := testLookup(t)
	if err := svc.cache.SaveKnownTitles(context.Background(), []string{"Balatro", "Elden Ring"}); err != nil {
		t.Fatal(err)
	}

	got := svc.Message("", "blatro")
	if !strings.Contains(got, "Balatro") {
		t.Fatalf("typo was not corrected: %q", got)
	}

	got = svc.Message("", "eldenring")
	if !strings.Contains(got, "Elden Ring") {
		t.Fatalf("compact title was not corrected: %q", got)
	}
}

func TestLookupShortAlias(t *testing.T) {
	svc := testLookup(t)
	got := svc.Message("", "re4")
	if !strings.Contains(got, "Resident Evil 4") {
		t.Fatalf("alias was not applied: %q", got)
	}
}

func TestApplyAliasCompactAndCyrillic(t *testing.T) {
	svc := testLookup(t)
	if got := svc.applyAlias("gta 5"); got != "Grand Theft Auto V" {
		t.Fatalf("gta 5: got %q", got)
	}
	if got := svc.applyAlias("бг3"); got != "Baldur's Gate 3" {
		t.Fatalf("бг3: got %q", got)
	}
	if got := svc.applyAlias("рдр2"); got != "Red Dead Redemption 2" {
		t.Fatalf("рдр2: got %q", got)
	}
	if got := svc.applyAlias("тлоу"); got != "The Last of Us" {
		t.Fatalf("тлоу: got %q", got)
	}
	if got := svc.applyAlias("cp2077"); got != "Cyberpunk 2077" {
		t.Fatalf("cp2077: got %q", got)
	}
}

func TestLookupCacheIgnoresCaseAndSpaces(t *testing.T) {
	svc := testLookup(t)
	first := svc.Message("", "Elden Ring")
	second := svc.Message("", "  ELDEN   RING! ")
	if first == "" || first != second {
		t.Fatalf("cache mismatch: %q vs %q", first, second)
	}
	if cache.NormalizeQuery("  ELDEN   RING! ") != "elden ring" {
		t.Fatal("normalize should collapse case and spaces")
	}
}

func TestGameTitleOmitsMissingYear(t *testing.T) {
	if got := gameTitle("Elden Ring", 0); got != "Elden Ring" {
		t.Fatalf("got %q", got)
	}
	if got := gameTitle("Elden Ring", 2022); got != "Elden Ring (2022)" {
		t.Fatalf("got %q", got)
	}
	if got := formatFound("Elden Ring", 2022, 60); got != "hesRight Elden Ring (2022) ⏳ Main Story 60 ч." {
		t.Fatalf("got %q", got)
	}
}
