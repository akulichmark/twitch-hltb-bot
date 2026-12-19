// Package twitch работает с Twitch Helix API: канал, текущая категория и обновление токена.
package twitch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"twitch-hltb-bot/internal/config"
)

type API struct {
	cfg    *config.Config
	http   *http.Client
	mu     sync.Mutex
	userID string
}

type ChannelInfo struct {
	GameID   string
	GameName string
}

func NewAPI(cfg *config.Config) *API {
	return &API{
		cfg:  cfg,
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

func (t *API) BroadcasterID() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.userID != "" {
		return t.userID, nil
	}

	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := t.getJSON("/helix/users", url.Values{"login": {t.cfg.Channel}}, &payload); err != nil {
		return "", err
	}
	if len(payload.Data) == 0 {
		return "", fmt.Errorf("канал '%s' не найден на Twitch", t.cfg.Channel)
	}
	t.userID = payload.Data[0].ID
	return t.userID, nil
}

func (t *API) CurrentChannel() (ChannelInfo, error) {
	broadcasterID, err := t.BroadcasterID()
	if err != nil {
		return ChannelInfo{}, err
	}

	var payload struct {
		Data []struct {
			GameID   string `json:"game_id"`
			GameName string `json:"game_name"`
		} `json:"data"`
	}
	if err := t.getJSON("/helix/channels", url.Values{"broadcaster_id": {broadcasterID}}, &payload); err != nil {
		return ChannelInfo{}, err
	}
	if len(payload.Data) == 0 {
		return ChannelInfo{}, nil
	}
	return ChannelInfo{
		GameID:   strings.TrimSpace(payload.Data[0].GameID),
		GameName: strings.TrimSpace(payload.Data[0].GameName),
	}, nil
}

func (t *API) TopGames(limit int) ([]ChannelInfo, error) {
	if limit <= 0 {
		limit = 500
	}

	games := make([]ChannelInfo, 0, limit)
	cursor := ""
	for len(games) < limit {
		first := 100
		if remain := limit - len(games); remain < first {
			first = remain
		}
		values := url.Values{"first": {fmt.Sprintf("%d", first)}}
		if cursor != "" {
			values.Set("after", cursor)
		}

		var payload struct {
			Data []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"data"`
			Pagination struct {
				Cursor string `json:"cursor"`
			} `json:"pagination"`
		}
		if err := t.getJSON("/helix/games/top", values, &payload); err != nil {
			return games, err
		}
		if len(payload.Data) == 0 {
			break
		}
		for _, item := range payload.Data {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			games = append(games, ChannelInfo{GameID: strings.TrimSpace(item.ID), GameName: name})
			if len(games) >= limit {
				break
			}
		}
		if payload.Pagination.Cursor == "" {
			break
		}
		cursor = payload.Pagination.Cursor
	}
	return games, nil
}

func (t *API) RefreshUserToken() error {
	if t.cfg.ClientID == "" || t.cfg.ClientSecret == "" || t.cfg.RefreshToken == "" {
		return fmt.Errorf("для обновления токена нужны TWITCH_CLIENT_ID, TWITCH_CLIENT_SECRET и TWITCH_REFRESH_TOKEN")
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", t.cfg.RefreshToken)
	form.Set("client_id", t.cfg.ClientID)
	form.Set("client_secret", t.cfg.ClientSecret)

	resp, err := t.http.PostForm("https://id.twitch.tv/oauth2/token", form)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("не удалось обновить токен: %d %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	if payload.AccessToken == "" {
		return fmt.Errorf("Twitch не вернул новый access token")
	}

	t.cfg.OAuthToken = payload.AccessToken
	if payload.RefreshToken != "" {
		t.cfg.RefreshToken = payload.RefreshToken
	}
	return nil
}

func (t *API) getJSON(path string, query url.Values, dest any) error {
	err := t.doGetJSON(path, query, dest)
	if err == nil {
		return nil
	}
	if !strings.Contains(err.Error(), "401") {
		return err
	}
	if refreshErr := t.RefreshUserToken(); refreshErr != nil {
		return err
	}
	return t.doGetJSON(path, query, dest)
}

func (t *API) doGetJSON(path string, query url.Values, dest any) error {
	endpoint := "https://api.twitch.tv" + path
	if encoded := query.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Client-Id", t.cfg.ClientID)
	req.Header.Set("Authorization", "Bearer "+t.cfg.OAuthToken)

	resp, err := t.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Twitch API %s: %d %s", path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return json.Unmarshal(raw, dest)
}
