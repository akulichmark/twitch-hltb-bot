// Package manual читает ручные значения времени прохождения из JSON-файла.
package manual

import (
	"encoding/json"
	"os"
	"strings"
)

type Times struct {
	path string
}

func New(path string) *Times {
	return &Times{path: path}
}

func (m *Times) Lookup(gameID, gameName string) (float64, bool) {
	raw, err := os.ReadFile(m.path)
	if err != nil {
		return 0, false
	}

	var data map[string]float64
	if err := json.Unmarshal(raw, &data); err != nil {
		return 0, false
	}

	if gameID != "" {
		if hours, ok := data[gameID]; ok {
			return hours, true
		}
	}
	if hours, ok := data[gameName]; ok {
		return hours, true
	}
	for key, hours := range data {
		if strings.EqualFold(key, gameName) {
			return hours, true
		}
	}
	return 0, false
}
