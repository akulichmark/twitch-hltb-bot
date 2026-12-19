// Package lookup собирает ответ бота: ручные значения, алиасы, SQLite-кэш, HLTB и запасной IGDB.
package lookup

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
	"twitch-hltb-bot/internal/aliases"
	"twitch-hltb-bot/internal/cache"
	"twitch-hltb-bot/internal/config"
	"twitch-hltb-bot/internal/hltb"
	"twitch-hltb-bot/internal/igdb"
	"twitch-hltb-bot/internal/manual"
	"twitch-hltb-bot/internal/query"
	"twitch-hltb-bot/internal/twitch"
)

const (
	NotFoundReply = "🎮 Игры нет в базах"
	igdbHitTTL    = 24 * time.Hour
)

type Service struct {
	cfg     config.Config
	igdb    *igdb.Client
	hltb    *hltb.Client
	cache   *cache.Store
	manual  *manual.Times
	aliases *aliases.Map
	api     *twitch.API
	group   singleflight.Group
}

func New(cfg config.Config) (*Service, error) {
	hitTTL := time.Duration(cfg.CacheTTLDays) * 24 * time.Hour
	store, err := cache.New(cfg.CacheFile, hitTTL, 12*time.Hour, 500)
	if err != nil {
		return nil, err
	}
	aliasMap, err := aliases.Load(cfg.AliasesFile)
	if err != nil {
		log.Printf("Алиасы: %v", err)
	} else {
		log.Printf("Загружено алиасов: %d", aliasMap.Len())
	}
	return &Service{
		cfg:     cfg,
		igdb:    igdb.New(cfg.ClientID, cfg.ClientSecret),
		hltb:    hltb.New(),
		cache:   store,
		manual:  manual.New(cfg.ManualTimes),
		aliases: aliasMap,
	}, nil
}

func (s *Service) Close() error {
	if s.cache == nil {
		return nil
	}
	return s.cache.Close()
}

func (s *Service) Cleanup(ctx context.Context) error {
	return s.cache.Cleanup(ctx)
}

func (s *Service) UseAPI(api *twitch.API) {
	s.api = api
}

func (s *Service) RefreshTopGames(ctx context.Context) error {
	if s.api == nil {
		return nil
	}
	games, err := s.api.TopGames(500)
	if err != nil {
		return err
	}
	titles := make([]string, 0, len(games))
	for _, game := range games {
		if _, ignored := s.cfg.Ignored[game.GameName]; ignored {
			continue
		}
		titles = append(titles, game.GameName)
	}
	if err := s.cache.SaveKnownTitles(ctx, titles); err != nil {
		return err
	}
	log.Printf("Словарь названий обновлён: %d игр из топа Twitch", len(titles))
	return nil
}

func (s *Service) Message(gameID, gameName string) string {
	reply, send := s.lookup(gameID, gameName)
	if !send {
		return ""
	}
	return reply
}

func (s *Service) lookup(gameID, gameName string) (string, bool) {
	gameName = strings.TrimSpace(gameName)
	if _, ignored := s.cfg.Ignored[gameName]; ignored {
		return NotFoundReply, true
	}

	if hours, ok := s.manual.Lookup(gameID, gameName); ok {
		if hours <= 0 {
			return fmt.Sprintf("🎮 %s - нет данных", gameTitle(gameName, 0)), true
		}
		return formatFound(gameName, 0, hours), true
	}

	userQuery := gameID == ""
	if userQuery {
		norm := cache.NormalizeQuery(gameName)
		if cache.IsGarbage(norm) && !s.aliases.Has(gameName) {
			return NotFoundReply, true
		}
		gameName = s.applyAlias(gameName)
	}

	parsed := query.Parse(gameName)
	queryKey := cacheQueryKey(gameID, parsed)
	ctx := context.Background()

	if cached, err := s.cache.Get(ctx, queryKey); err != nil {
		log.Printf("Кэш: %v", err)
	} else if cached.FoundInCache {
		if cached.IsMiss {
			if gameID != "" {
				return NotFoundReply, true
			}
			if _, ok := s.correctTitle(ctx, parsed.Clean); !ok {
				return NotFoundReply, true
			}
		} else {
			return formatGame(cached.Game), true
		}
	}

	type lookupOutcome struct {
		reply string
	}
	value, err, _ := s.group.Do(queryKey, func() (any, error) {
		return lookupOutcome{reply: s.lookupRemote(ctx, gameID, gameName, parsed, queryKey)}, nil
	})
	if err != nil {
		log.Printf("Поиск: %v", err)
		return NotFoundReply, true
	}
	return value.(lookupOutcome).reply, true
}

func (s *Service) lookupRemote(ctx context.Context, gameID, gameName string, parsed query.GameQuery, queryKey string) string {
	if cached, err := s.cache.Get(ctx, queryKey); err == nil && cached.FoundInCache {
		if cached.IsMiss {
			if gameID != "" {
				return NotFoundReply
			}
			if _, ok := s.correctTitle(ctx, parsed.Clean); !ok {
				return NotFoundReply
			}
		} else {
			return formatGame(cached.Game)
		}
	}

	searchName := parsed.Raw
	if gameID == "" {
		if corrected, ok := s.correctTitle(ctx, parsed.Clean); ok && !strings.EqualFold(corrected, parsed.Clean) {
			log.Printf("Исправление запроса %q -> %q", parsed.Raw, corrected)
			if game, found, err := s.cache.GetByTitle(ctx, corrected); err != nil {
				log.Printf("Кэш: %v", err)
			} else if found {
				s.saveHit(ctx, game, 0, queryKey)
				return formatGame(game)
			}
			searchName = corrected
			if parsed.Year > 0 {
				searchName = fmt.Sprintf("%s (%d)", corrected, parsed.Year)
			}
		}
	}

	hltbFailed := false
	match, found, err := s.hltb.Search(searchName, s.cfg.HLTBMinSim)
	if err != nil {
		hltbFailed = true
		log.Printf("HLTB: %v", err)
	} else if found {
		game := cache.Game{
			Key:       hltbGameKey(match),
			Title:     match.Name,
			Year:      firstYear(match.Year, parsed.Year),
			MainStory: match.Hours,
			HasTime:   match.HasTime,
			Source:    "hltb",
		}
		s.saveHit(ctx, game, 0, queryAliases(queryKey, gameID, parsed, game)...)
		return formatGame(game)
	}

	if searchName != parsed.Raw {
		match, found, err = s.hltb.Search(parsed.Raw, s.cfg.HLTBMinSim)
		if err != nil {
			hltbFailed = true
			log.Printf("HLTB: %v", err)
		} else if found {
			game := cache.Game{
				Key:       hltbGameKey(match),
				Title:     match.Name,
				Year:      firstYear(match.Year, parsed.Year),
				MainStory: match.Hours,
				HasTime:   match.HasTime,
				Source:    "hltb",
			}
			s.saveHit(ctx, game, 0, queryAliases(queryKey, gameID, parsed, game)...)
			return formatGame(game)
		}
	}

	if game, ok := s.lookupIGDB(gameID, gameName, parsed); ok {
		s.saveHit(ctx, game, igdbHitTTL, queryAliases(queryKey, gameID, parsed, game)...)
		return formatGame(game)
	}

	if !hltbFailed {
		if err := s.cache.SaveMiss(ctx, queryKey); err != nil {
			log.Printf("Кэш: %v", err)
		}
	}
	return NotFoundReply
}

func (s *Service) correctTitle(ctx context.Context, clean string) (string, bool) {
	titles, err := s.cache.KnownTitles(ctx)
	if err != nil {
		log.Printf("Кэш: %v", err)
		return "", false
	}
	return query.FindBestTitleMatch(clean, titles)
}

func (s *Service) applyAlias(gameName string) string {
	if s.aliases == nil {
		return gameName
	}
	if title, ok := s.aliases.Lookup(gameName); ok {
		return title
	}
	return gameName
}

func (s *Service) lookupIGDB(gameID, gameName string, parsed query.GameQuery) (cache.Game, bool) {
	if !s.igdb.Enabled() {
		log.Printf("IGDB пропущен: нет TWITCH_CLIENT_SECRET, используется только HLTB")
		return cache.Game{}, false
	}

	candidates := []igdb.Match{}
	if gameID != "" {
		candidates = append(candidates, igdb.Match{ID: gameID, Name: gameName})
	} else {
		matches, err := s.igdb.FindGames(parsed.Raw, s.cfg.HLTBMinSim)
		if err != nil {
			log.Printf("IGDB search: %v", err)
			return cache.Game{}, false
		}
		candidates = matches
	}

	for _, match := range candidates {
		hours, found, err := s.igdb.TimeToBeatHours(match.ID)
		if err != nil {
			log.Printf("IGDB: %v", err)
			continue
		}
		if !found {
			continue
		}
		return cache.Game{
			Key:       "igdb:" + match.ID,
			Title:     match.Name,
			Year:      firstYear(match.Year, parsed.Year),
			MainStory: hours,
			HasTime:   true,
			Source:    "igdb",
		}, true
	}
	return cache.Game{}, false
}

func (s *Service) saveHit(ctx context.Context, game cache.Game, ttl time.Duration, aliases ...string) {
	var err error
	if ttl > 0 {
		err = s.cache.SaveHitTTL(ctx, game, ttl, aliases...)
	} else {
		err = s.cache.SaveHit(ctx, game, aliases...)
	}
	if err != nil {
		log.Printf("Кэш: %v", err)
	}
}

func cacheQueryKey(gameID string, parsed query.GameQuery) string {
	if gameID != "" {
		return "twitch:" + gameID
	}
	return "q:" + normalizeCacheKey(parsed.CacheKey())
}

func normalizeCacheKey(key string) string {
	name, suffix, found := strings.Cut(key, "|")
	name = cache.NormalizeQuery(name)
	if found {
		return name + "|" + suffix
	}
	return name
}

func queryAliases(queryKey, gameID string, parsed query.GameQuery, game cache.Game) []string {
	aliases := []string{queryKey}
	if gameID != "" {
		aliases = append(aliases, "twitch:"+gameID)
	}

	titleQuery := query.Parse(game.Title)
	titleQuery.Year = 0
	titleQuery.Original = false
	titleQuery.Remake = false
	titleKey := "q:" + normalizeCacheKey(titleQuery.CacheKey())

	if parsed.Year == 0 && !parsed.Original && !parsed.Remake {
		aliases = append(aliases, titleKey)
	}
	if game.Year > 0 {
		aliases = append(aliases, titleKey+"|"+query.Itoa(game.Year))
	}
	return aliases
}

func hltbGameKey(match hltb.Match) string {
	if match.ID > 0 {
		return "hltb:" + query.Itoa(match.ID)
	}
	key := "title:" + strings.ToLower(strings.TrimSpace(match.Name))
	if match.Year > 0 {
		return key + ":" + query.Itoa(match.Year)
	}
	return key
}

func formatGame(game cache.Game) string {
	if !game.HasTime {
		return fmt.Sprintf("🎮 %s - нет данных", gameTitle(game.Title, game.Year))
	}
	return formatFound(game.Title, game.Year, game.MainStory)
}

func formatFound(gameName string, year int, hours float64) string {
	return fmt.Sprintf("hesRight %s ⏳ Main Story %s ч.", gameTitle(gameName, year), formatHours(hours))
}

func gameTitle(gameName string, year int) string {
	name := query.Parse(gameName).Clean
	if name == "" {
		name = gameName
	}
	if year > 0 {
		return fmt.Sprintf("%s (%d)", name, year)
	}
	return name
}

func firstYear(values ...int) int {
	for _, year := range values {
		if year > 0 {
			return year
		}
	}
	return 0
}

func formatHours(hours float64) string {
	if math.Abs(hours-math.Round(hours)) < 0.05 {
		return fmt.Sprintf("%.0f", math.Round(hours))
	}
	return fmt.Sprintf("%.1f", hours)
}
