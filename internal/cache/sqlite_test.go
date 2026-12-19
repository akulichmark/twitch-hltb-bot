package cache

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizeAndGarbage(t *testing.T) {
	if got := NormalizeQuery("  Elden   Ring! "); got != "elden ring" {
		t.Fatalf("normalize: %q", got)
	}
	if !IsGarbage(NormalizeQuery("12345")) {
		t.Fatal("digits should be garbage")
	}
	if !IsGarbage(NormalizeQuery("???")) {
		t.Fatal("punctuation should be garbage")
	}
	if !IsGarbage(NormalizeQuery("a")) {
		t.Fatal("too short should be garbage")
	}
	if IsGarbage(NormalizeQuery("RE2")) {
		t.Fatal("RE2 should be a valid query")
	}
}

func TestStoreHitMissAndAlias(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "cache.db"), time.Hour, time.Hour, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	game := Game{Key: "hltb:1", Title: "Elden Ring", Year: 2022, MainStory: 60, HasTime: true, Source: "hltb"}
	if err := store.SaveHit(ctx, game, "q:elden ring", "q:elden ring|2022", "twitch:512953"); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, "q:elden ring")
	if err != nil {
		t.Fatal(err)
	}
	if !got.FoundInCache || got.IsMiss || got.Game.Title != "Elden Ring" {
		t.Fatalf("hit: %+v", got)
	}

	alias, err := store.Get(ctx, "twitch:512953")
	if err != nil {
		t.Fatal(err)
	}
	if alias.Game.Key != "hltb:1" {
		t.Fatalf("alias: %+v", alias)
	}

	titles, err := store.KnownTitles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(titles) == 0 || titles[0] != "Elden Ring" {
		t.Fatalf("known titles: %v", titles)
	}

	byTitle, found, err := store.GetByTitle(ctx, "elden ring")
	if err != nil {
		t.Fatal(err)
	}
	if !found || byTitle.Key != "hltb:1" {
		t.Fatalf("get by title: %+v found=%v", byTitle, found)
	}

	if err := store.SaveMiss(ctx, "q:no such game"); err != nil {
		t.Fatal(err)
	}
	miss, err := store.Get(ctx, "q:no such game")
	if err != nil {
		t.Fatal(err)
	}
	if !miss.FoundInCache || !miss.IsMiss {
		t.Fatalf("miss: %+v", miss)
	}
}

func TestCleanupTrimsMisses(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "cache.db"), time.Hour, time.Hour, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.SaveMiss(ctx, "q:one"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if err := store.SaveMiss(ctx, "q:two"); err != nil {
		t.Fatal(err)
	}
	if err := store.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}

	first, err := store.Get(ctx, "q:one")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Get(ctx, "q:two")
	if err != nil {
		t.Fatal(err)
	}
	if first.FoundInCache {
		t.Fatal("older miss should be trimmed")
	}
	if !second.FoundInCache || !second.IsMiss {
		t.Fatalf("newer miss should stay: %+v", second)
	}
}
