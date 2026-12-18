package bot

import "testing"

func TestChatSafeReply(t *testing.T) {
	okReplies := []string{
		"hesRight Elden Ring (2022) ⏳ Main Story 60 ч.",
		"🎮 Игры нет в базах",
		"🎮 Celeste - нет данных",
	}
	for _, reply := range okReplies {
		got, ok := ChatSafeReply(reply)
		if !ok || got != reply {
			t.Fatalf("allowed reply rejected: %q", reply)
		}
	}

	blocked := []string{
		"OAuth token expired",
		"TWITCH_CLIENT_SECRET missing",
		"не удалось обновить токен: 401",
		"Bearer abc",
		"internal server error",
	}
	for _, reply := range blocked {
		if _, ok := ChatSafeReply(reply); ok {
			t.Fatalf("sensitive reply leaked: %q", reply)
		}
	}
}

func TestParseCommandWithGameName(t *testing.T) {
	query, ok := ParseCommand("!hltb Elden Ring", "!hltb")
	if !ok || query != "Elden Ring" {
		t.Fatalf("got query=%q ok=%v", query, ok)
	}

	query, ok = ParseCommand("!hltb", "!hltb")
	if !ok || query != "" {
		t.Fatalf("plain command failed: query=%q ok=%v", query, ok)
	}

	if _, ok := ParseCommand("hello !hltb", "!hltb"); ok {
		t.Fatal("command in the middle of a message should be ignored")
	}
}
