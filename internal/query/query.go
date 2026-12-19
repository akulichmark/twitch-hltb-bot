// Package query разбирает название игры из чата: год, remake/original и ключ кэша.
package query

import (
	"regexp"
	"strings"
	"time"
)

var (
	yearPattern    = regexp.MustCompile(`(?i)(?:[\(\[]\s*)?\b((?:19|20)\d{2})\b(?:\s*[\)\]])?`)
	spacePattern   = regexp.MustCompile(`\s+`)
	editionPattern = regexp.MustCompile(`(?i)\b(original|classic|remake|remaster(?:ed)?)\b`)
)

type GameQuery struct {
	Raw      string
	Clean    string
	Year     int
	Original bool
	Remake   bool
}

func Parse(name string) GameQuery {
	raw := strings.TrimSpace(name)
	query := GameQuery{Raw: raw, Clean: raw}

	if match := yearPattern.FindStringSubmatch(raw); len(match) == 2 {
		if year := Atoi(match[1]); isReleaseYear(year) {
			query.Year = year
		}
	}

	lower := strings.ToLower(raw)
	query.Original = strings.Contains(lower, "original") || strings.Contains(lower, "classic")
	query.Remake = strings.Contains(lower, "remake") || strings.Contains(lower, "remaster")

	clean := raw
	if query.Year > 0 {
		clean = yearPattern.ReplaceAllString(clean, " ")
	}
	clean = editionPattern.ReplaceAllString(clean, " ")
	clean = strings.NewReplacer("(", " ", ")", " ", "[", " ", "]", " ", ":", " ", "-", " ").Replace(clean)
	clean = spacePattern.ReplaceAllString(clean, " ")
	query.Clean = strings.TrimSpace(clean)
	if query.Clean == "" {
		query.Clean = raw
	}
	return query
}

func (q GameQuery) CacheKey() string {
	key := strings.ToLower(q.Clean)
	if q.Year > 0 {
		return key + "|" + Itoa(q.Year)
	}
	if q.Original {
		return key + "|original"
	}
	if q.Remake {
		return key + "|remake"
	}
	return key
}

func isReleaseYear(year int) bool {
	if year < 1970 {
		return false
	}
	return year <= time.Now().UTC().Year()+1
}

func ReleaseYear(unix int64) int {
	if unix <= 0 {
		return 0
	}
	return time.Unix(unix, 0).UTC().Year()
}

func Similarity(a, b string) float64 {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}
	distance := levenshtein(a, b)
	maxLen := len([]rune(a))
	if other := len([]rune(b)); other > maxLen {
		maxLen = other
	}
	return 1 - float64(distance)/float64(maxLen)
}

func Atoi(value string) int {
	n := 0
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int(ch-'0')
	}
	return n
}

func Itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}

func levenshtein(a, b string) int {
	ar := []rune(a)
	br := []rune(b)
	prev := make([]int, len(br)+1)
	curr := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		curr[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 0
			if ar[i-1] != br[j-1] {
				cost = 1
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min(del, min(ins, sub))
		}
		prev, curr = curr, prev
	}
	return prev[len(br)]
}
