package query

import (
	"strings"
	"unicode"
)

func Compact(s string) []rune {
	var out []rune
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out = append(out, r)
		}
	}
	return out
}

func DamerauLevenshtein(a, b []rune) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}

	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			m := d[i-1][j] + 1
			if del := d[i][j-1] + 1; del < m {
				m = del
			}
			if sub := d[i-1][j-1] + cost; sub < m {
				m = sub
			}
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				if trans := d[i-2][j-2] + cost; trans < m {
					m = trans
				}
			}
			d[i][j] = m
		}
	}
	return d[la][lb]
}

func FindBestTitleMatch(raw string, candidates []string) (string, bool) {
	q := Compact(raw)
	if len(q) < 4 {
		return "", false
	}

	maxAllowedDist := 2
	if len(q) <= 5 {
		maxAllowedDist = 1
	}

	bestTitle := ""
	bestScore := 0.0

	for _, title := range candidates {
		c := Compact(title)
		if len(c) == 0 {
			continue
		}
		if differentNumberedParts(raw, title, q, c) {
			continue
		}

		diff := len(q) - len(c)
		if diff < 0 {
			diff = -diff
		}
		if diff > maxAllowedDist {
			continue
		}

		dist := DamerauLevenshtein(q, c)
		if dist > maxAllowedDist {
			continue
		}

		maxLen := len(q)
		if len(c) > maxLen {
			maxLen = len(c)
		}
		score := 1.0 - float64(dist)/float64(maxLen)
		if score >= 0.75 && score > bestScore {
			bestScore = score
			bestTitle = title
		}
	}

	return bestTitle, bestTitle != ""
}

func differentNumberedParts(raw, title string, compactRaw, compactTitle []rune) bool {
	stemRaw, partRaw, okRaw := numberedPart(raw)
	stemTitle, partTitle, okTitle := numberedPart(title)
	if okRaw && okTitle && compactEqual(stemRaw, stemTitle) && normalizePart(partRaw) != normalizePart(partTitle) {
		return true
	}
	if okRaw != okTitle {
		stem := stemRaw
		other := title
		if okTitle {
			stem = stemTitle
			other = raw
		}
		if compactEqual(stem, other) {
			return true
		}
	}
	return compactSequelMismatch(compactRaw, compactTitle)
}

func numberedPart(title string) (string, string, bool) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(title)))
	if len(fields) < 2 {
		return "", "", false
	}
	last := strings.Trim(fields[len(fields)-1], "()[]:.")
	if isDigits(last) || romanValue(last) > 0 {
		return strings.Join(fields[:len(fields)-1], " "), last, true
	}
	return "", "", false
}

func compactSequelMismatch(a, b []rune) bool {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	if i < 4 {
		return false
	}
	sufA, sufB := string(a[i:]), string(b[i:])
	if sufA == "" && sufB == "" {
		return false
	}
	if sufA == "" {
		return isSequelToken(sufB)
	}
	if sufB == "" {
		return isSequelToken(sufA)
	}
	return isSequelToken(sufA) && isSequelToken(sufB) && normalizePart(sufA) != normalizePart(sufB)
}

func compactEqual(a, b string) bool {
	return string(Compact(a)) == string(Compact(b))
}

func isSequelToken(s string) bool {
	return isDigits(s) || romanValue(s) > 0
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func normalizePart(s string) string {
	if isDigits(s) {
		return s
	}
	if value := romanValue(s); value > 0 {
		return Itoa(value)
	}
	return s
}

func romanValue(s string) int {
	if s == "" || len(s) > 6 {
		return 0
	}
	values := map[rune]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100, 'd': 500, 'm': 1000}
	total := 0
	prev := 0
	for i := len(s) - 1; i >= 0; i-- {
		value, ok := values[rune(s[i])]
		if !ok {
			return 0
		}
		if value < prev {
			total -= value
		} else {
			total += value
			prev = value
		}
	}
	if total <= 0 || total > 20 {
		return 0
	}
	return total
}
