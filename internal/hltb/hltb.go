// Package hltb ищет Main Story время на HowLongToBeat.
package hltb

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"time"

	"twitch-hltb-bot/internal/query"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

type Client struct {
	http     *http.Client
	mu       sync.Mutex
	token    string
	hpKey    string
	hpVal    string
	ready    bool
	lastCall time.Time
}

type searchResponse struct {
	Data []game `json:"data"`
}

type game struct {
	GameID       int    `json:"game_id"`
	GameName     string `json:"game_name"`
	GameAlias    string `json:"game_alias"`
	CompMain     int    `json:"comp_main"`
	ReleaseWorld int    `json:"release_world"`
}

type Match struct {
	ID         int
	Name       string
	Year       int
	Hours      float64
	HasTime    bool
	Similarity float64
}

func New() *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		http: &http.Client{Timeout: 25 * time.Second, Jar: jar},
	}
}

func (c *Client) Search(gameName string, minSimilarity float64) (Match, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	parsed := query.Parse(gameName)
	games, err := c.searchLocked(parsed.Clean)
	if err != nil {
		return Match{}, false, err
	}
	if len(games) == 0 && parsed.Clean != parsed.Raw {
		games, err = c.searchLocked(parsed.Raw)
		if err != nil {
			return Match{}, false, err
		}
	}
	if len(games) == 0 {
		return Match{}, false, nil
	}

	best := Match{}
	bestScore := -1.0
	for _, item := range games {
		sim := query.Similarity(parsed.Clean, item.GameName)
		if item.GameAlias != "" {
			if aliasSim := query.Similarity(parsed.Clean, item.GameAlias); aliasSim > sim {
				sim = aliasSim
			}
		}
		if sim < minSimilarity {
			continue
		}

		score := sim
		alias := strings.ToLower(item.GameAlias + " " + item.GameName)
		if parsed.Year > 0 {
			if item.ReleaseWorld == parsed.Year {
				score += 1
			} else if item.ReleaseWorld > 0 {
				score -= 0.4
			}
			if parsed.Year < 2010 && strings.Contains(alias, "remake") {
				score -= 0.5
			}
		} else if parsed.Original {
			if strings.Contains(alias, "remake") {
				score -= 0.5
			}
		} else if parsed.Remake {
			if strings.Contains(alias, "remake") {
				score += 0.2
			}
		}

		if score > bestScore {
			bestScore = score
			best = Match{
				ID:         item.GameID,
				Name:       item.GameName,
				Year:       item.ReleaseWorld,
				Similarity: sim,
			}
			if item.CompMain > 0 {
				best.Hours = float64(item.CompMain) / 3600
				best.HasTime = true
			}
		}
	}

	if best.Similarity < minSimilarity {
		return best, false, nil
	}
	return best, true, nil
}

func (c *Client) searchLocked(gameName string) ([]game, error) {
	if err := c.ensureSessionLocked(); err != nil {
		return nil, err
	}

	games, status, err := c.doSearchLocked(gameName)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		c.token = ""
		if err := c.refreshTokenLocked(); err != nil {
			return nil, err
		}
		games, status, err = c.doSearchLocked(gameName)
		if err != nil {
			return nil, err
		}
	}
	if status == http.StatusTooManyRequests {
		return nil, fmt.Errorf("HLTB rate limited: %d", status)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("HLTB search error: %d", status)
	}
	return games, nil
}

func (c *Client) ensureSessionLocked() error {
	if c.ready && c.token != "" {
		return nil
	}

	req, err := http.NewRequest(http.MethodGet, "https://howlongtobeat.com/", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	c.ready = true
	return c.refreshTokenLocked()
}

func (c *Client) refreshTokenLocked() error {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("https://howlongtobeat.com/api/search/site/init?t=%d", time.Now().UnixMilli()), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Referer", "https://howlongtobeat.com/")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HLTB init error: %d", resp.StatusCode)
	}

	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	token, _ := payload["token"].(string)
	if token == "" {
		return fmt.Errorf("HLTB init did not return a token")
	}
	c.token = token
	c.hpKey, _ = payload["hpKey"].(string)
	c.hpVal, _ = payload["hpVal"].(string)
	return nil
}

func (c *Client) doSearchLocked(gameName string) ([]game, int, error) {
	payload := map[string]any{
		"searchType":  "games",
		"searchTerms": strings.Fields(gameName),
		"searchPage":  1,
		"size":        20,
		"searchOptions": map[string]any{
			"games": map[string]any{
				"userId":        0,
				"platform":      "",
				"sortCategory":  "popular",
				"rangeCategory": "main",
				"rangeTime":     map[string]any{"min": 0, "max": 0},
				"gameplay":      map[string]any{"perspective": "", "flow": "", "genre": "", "difficulty": ""},
				"rangeYear":     map[string]any{"min": "", "max": ""},
				"modifier":      "",
			},
			"users":      map[string]any{"sortCategory": "postcount"},
			"lists":      map[string]any{"sortCategory": "follows"},
			"filter":     "",
			"sort":       0,
			"randomizer": 0,
		},
		"useCache": true,
	}
	if c.hpKey != "" && c.hpVal != "" {
		payload[c.hpKey] = c.hpVal
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}

	c.waitTurnLocked()

	req, err := http.NewRequest(http.MethodPost, "https://howlongtobeat.com/api/search/site", bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", "https://howlongtobeat.com/")
	req.Header.Set("Origin", "https://howlongtobeat.com")
	req.Header.Set("x-auth-token", c.token)
	if c.hpKey != "" && c.hpVal != "" {
		req.Header.Set("x-hp-key", c.hpKey)
		req.Header.Set("x-hp-val", c.hpVal)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, nil
	}

	var parsed searchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, resp.StatusCode, err
	}
	return parsed.Data, resp.StatusCode, nil
}

func (c *Client) waitTurnLocked() {
	const minInterval = 2 * time.Second
	if !c.lastCall.IsZero() {
		if wait := minInterval - time.Since(c.lastCall); wait > 0 {
			time.Sleep(wait)
		}
	}
	c.lastCall = time.Now()
}
