package aliases

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLookupCompactAndCyrillic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aliases.json")
	raw := []byte(`{"gta5":"Grand Theft Auto V","бг3":"Baldur's Gate 3","re4":"Resident Evil 4","cp2077":"Cyberpunk 2077"}`)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string]string{
		"gta5":          "Grand Theft Auto V",
		"gta 5":         "Grand Theft Auto V",
		"GTA-5":         "Grand Theft Auto V",
		"бг3":           "Baldur's Gate 3",
		"БГ 3":          "Baldur's Gate 3",
		"re4":           "Resident Evil 4",
		"re4 (2005)":    "Resident Evil 4 (2005)",
		"cp2077":        "Cyberpunk 2077",
		"Resident Evil": "",
	}
	for query, want := range cases {
		got, ok := m.Lookup(query)
		if want == "" {
			if ok {
				t.Fatalf("%q unexpectedly matched %q", query, got)
			}
			continue
		}
		if !ok || got != want {
			t.Fatalf("%q: got %q ok=%v, want %q", query, got, ok, want)
		}
	}
}
