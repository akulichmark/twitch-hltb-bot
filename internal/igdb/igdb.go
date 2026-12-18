// Package igdb ходит в IGDB за запасным временем прохождения, если задан TWITCH_CLIENT_SECRET.
package igdb

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"twitch-hltb-bot/internal/query"
)

type Client struct {
	clientID     string
	clientSecret string
	http         *http.Client
	mu           sync.Mutex
	appToken     string
	expiresAt    time.Time
}

type timeToBeat struct {
	GameID     int `json:"game_id"`
	Hastily    int `json:"hastily"`
	Normally   int `json:"normally"`
	Completely int `json:"completely"`
}

type apiGame struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	FirstReleaseDate int64  `json:"first_release_date"`
}

type Match struct {
	ID         string
	Name       string
	Year       int
	Similarity float64
	Score      float64
}

func New(clientID, clientSecret string) *Client {
	return &Client{
		clientID:     clientID,
		clientSecret: clientSecret,
		http:         &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) Enabled() bool {
	return c.clientID != "" && c.clientSecret != ""
}

func (c *Client) FindGames(gameName string, minSimilarity float64) ([]Match, error) {
	gameName = strings.TrimSpace(gameName)
	if !c.Enabled() || gameName == "" {
		return nil, nil
	}

	token, err := c.accessToken()
	if err != nil {
		return nil, err
	}

	parsed := query.Parse(gameName)
	escaped := strings.ReplaceAll(parsed.Clean, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	body := fmt.Sprintf(`search "%s"; fields id,name,first_release_date; limit 20;`, escaped)

	req, err := http.NewRequest(http.MethodPost, "https://api.igdb.com/v4/games", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Client-ID", c.clientID)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IGDB search error: %d %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var rows []apiGame
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}

	matches := make([]Match, 0, len(rows))
	for _, row := range rows {
		sim := query.Similarity(parsed.Clean, row.Name)
		if sim < minSimilarity {
			continue
		}
		score := sim
		year := query.ReleaseYear(row.FirstReleaseDate)
		if parsed.Year > 0 {
			if year == parsed.Year {
				score += 1
			} else if year > 0 {
				score -= 0.4
			}
		} else if parsed.Original && year > 0 {
			score += float64(3000-year) / 10000
		} else if year > 0 {
			score += float64(year) / 10000
		}
		matches = append(matches, Match{
			ID:         fmt.Sprintf("%d", row.ID),
			Name:       row.Name,
			Year:       year,
			Similarity: sim,
			Score:      score,
		})
	}

	for i := 0; i < len(matches); i++ {
		for j := i + 1; j < len(matches); j++ {
			if matches[j].Score > matches[i].Score {
				matches[i], matches[j] = matches[j], matches[i]
			}
		}
	}
	return matches, nil
}

func (c *Client) TimeToBeatHours(gameID string) (float64, bool, error) {
	if !c.Enabled() || strings.TrimSpace(gameID) == "" {
		return 0, false, nil
	}

	token, err := c.accessToken()
	if err != nil {
		return 0, false, err
	}

	body := fmt.Sprintf("fields game_id,hastily,normally,completely; where game_id = %s;", gameID)
	req, err := http.NewRequest(http.MethodPost, "https://api.igdb.com/v4/game_time_to_beats", strings.NewReader(body))
	if err != nil {
		return 0, false, err
	}
	req.Header.Set("Client-ID", c.clientID)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("IGDB error: %d %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var rows []timeToBeat
	if err := json.Unmarshal(raw, &rows); err != nil {
		return 0, false, err
	}
	if len(rows) == 0 {
		return 0, false, nil
	}

	seconds := rows[0].Normally
	if seconds <= 0 {
		seconds = rows[0].Hastily
	}
	if seconds <= 0 {
		return 0, false, nil
	}
	return float64(seconds) / 3600, true, nil
}

func (c *Client) accessToken() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.appToken != "" && time.Now().Before(c.expiresAt) {
		return c.appToken, nil
	}

	form := url.Values{}
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	form.Set("grant_type", "client_credentials")

	resp, err := c.http.PostForm("https://id.twitch.tv/oauth2/token", form)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("IGDB auth error: %d %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	if payload.AccessToken == "" {
		return "", fmt.Errorf("IGDB auth did not return a token")
	}

	c.appToken = payload.AccessToken
	expire := payload.ExpiresIn - 60
	if expire < 60 {
		expire = 60
	}
	c.expiresAt = time.Now().Add(time.Duration(expire) * time.Second)
	return c.appToken, nil
}
