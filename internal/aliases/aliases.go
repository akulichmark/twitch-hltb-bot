// Package aliases читает короткие названия игр из JSON-файла.
package aliases

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"twitch-hltb-bot/internal/query"
)

type Map struct {
	byCompact map[string]string
}

func Load(path string) (*Map, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return empty(), err
	}

	var data map[string]string
	if err := json.Unmarshal(raw, &data); err != nil {
		return empty(), err
	}

	out := empty()
	for key, title := range data {
		compactKey := string(query.Compact(key))
		title = strings.TrimSpace(title)
		if compactKey == "" || title == "" {
			continue
		}
		out.byCompact[compactKey] = title
	}
	return out, nil
}

func empty() *Map {
	return &Map{byCompact: map[string]string{}}
}

func (m *Map) Lookup(gameName string) (string, bool) {
	if m == nil {
		return "", false
	}

	if title, ok := m.byCompact[string(query.Compact(gameName))]; ok {
		return title, true
	}

	parsed := query.Parse(gameName)
	title, ok := m.byCompact[string(query.Compact(parsed.Clean))]
	if !ok {
		return "", false
	}
	if parsed.Year > 0 && query.Parse(title).Year == 0 {
		return fmt.Sprintf("%s (%d)", title, parsed.Year), true
	}
	return title, true
}

func (m *Map) Has(gameName string) bool {
	_, ok := m.Lookup(gameName)
	return ok
}

func (m *Map) Len() int {
	if m == nil {
		return 0
	}
	return len(m.byCompact)
}
