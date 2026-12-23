package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	chartTTL    = 5 * time.Minute
	mediaTTL    = 6 * time.Hour
	mediaKeep   = 7 * 24 * time.Hour
	mediaChunk  = 50
	searchLimit = 40
)

var sorts = []string{"top-trending", "up-and-coming", "top-playing-now", "fun-with-friends", "top-revisited"}

// Game is one experience as the preview draws it.
type Game struct {
	UniverseID     int64  `json:"universeId"`
	Name           string `json:"name"`
	PlayerCount    int64  `json:"playerCount"`
	TotalUpVotes   int64  `json:"totalUpVotes"`
	TotalDownVotes int64  `json:"totalDownVotes"`
	Icon           string `json:"icon"`
	Thumb          string `json:"thumb"`
	Created        string `json:"created"`
}

// Charts is the last known line-up of every chart.
type Charts struct {
	FetchedAt time.Time         `json:"fetchedAt"`
	Charts    map[string][]Game `json:"charts"`
	// Failed lists charts Roblox did not return this time. They hold older games, or none.
	Failed []string `json:"failed"`
}

type media struct {
	Icon    string    `json:"icon"`
	Thumb   string    `json:"thumb"`
	Created string    `json:"created"`
	At      time.Time `json:"at"`
}

type cacheFile struct {
	Charts *Charts         `json:"charts"`
	Media  map[int64]media `json:"media"`
}

// Client reads Roblox's public web APIs. No login is involved.
type Client struct {
	get     func(rawURL string, out any) error
	path    string
	session string

	chartsMu sync.Mutex
	charts   *Charts

	mediaMu sync.Mutex
	media   map[int64]media
}

func newClient(dir string) *Client {
	c := &Client{
		get:     httpGet,
		path:    filepath.Join(dir, "roblox.json"),
		session: newSessionID(),
		media:   map[int64]media{},
	}
	if raw, err := os.ReadFile(c.path); err == nil {
		var saved cacheFile
		if json.Unmarshal(raw, &saved) == nil {
			c.charts = saved.Charts
			if saved.Media != nil {
				c.media = saved.Media
			}
		}
	}
	return c
}

func newSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

func httpGet(rawURL string, out any) error {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "roctrpreview/"+version+" (+https://github.com/eiei114/roctrpreview)")
	req.Header.Set("Accept", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (c *Client) sortURL(sort string) string {
	return "https://apis.roblox.com/explore-api/v1/get-sort-content?device=Desktop&sessionId=" +
		c.session + "&sortId=" + url.QueryEscape(sort)
}

func (c *Client) fetchSort(sort string) ([]Game, error) {
	var body struct {
		Games []Game `json:"games"`
	}
	if err := c.get(c.sortURL(sort), &body); err != nil {
		return nil, err
	}
	if len(body.Games) == 0 {
		return nil, errors.New("Roblox returned no games")
	}
	return body.Games, nil
}

// Charts returns every chart. fresh skips the five-minute cache.
// When Roblox fails, the previous line-up is returned with Failed filled in.
func (c *Client) Charts(fresh bool) (*Charts, error) {
	c.chartsMu.Lock()
	defer c.chartsMu.Unlock()

	if !fresh && c.charts != nil && len(c.charts.Failed) == 0 && time.Since(c.charts.FetchedAt) < chartTTL {
		return c.charts, nil
	}

	lists := make([][]Game, len(sorts))
	errs := make([]error, len(sorts))
	var wg sync.WaitGroup
	for i, sort := range sorts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lists[i], errs[i] = c.fetchSort(sort)
		}()
	}
	wg.Wait()

	next := &Charts{FetchedAt: time.Now(), Charts: map[string][]Game{}, Failed: []string{}}
	for i, sort := range sorts {
		if errs[i] == nil {
			next.Charts[sort] = lists[i]
			continue
		}
		next.Failed = append(next.Failed, sort)
		next.Charts[sort] = []Game{}
		if c.charts != nil && c.charts.Charts[sort] != nil {
			next.Charts[sort] = slices.Clone(c.charts.Charts[sort])
		}
	}
	if len(next.Failed) == len(sorts) {
		if c.charts == nil {
			return nil, errors.Join(errs...)
		}
		next.FetchedAt = c.charts.FetchedAt
	}

	all := make([][]Game, 0, len(sorts))
	for _, sort := range sorts {
		all = append(all, next.Charts[sort])
	}
	c.addMedia(all...)
	c.charts = next
	c.save()
	return next, nil
}

// Search returns the experiences Roblox lists for query.
func (c *Client) Search(query string) ([]Game, error) {
	var body struct {
		SearchResults []struct {
			Contents []Game `json:"contents"`
		} `json:"searchResults"`
	}
	err := c.get("https://apis.roblox.com/search-api/omni-search?pageType=all&pageToken=&searchQuery="+
		url.QueryEscape(query)+"&sessionId="+c.session, &body)
	if err != nil {
		return nil, err
	}
	games := []Game{}
	seen := map[int64]bool{}
	for _, group := range body.SearchResults {
		for _, g := range group.Contents {
			if g.UniverseID == 0 || seen[g.UniverseID] || len(games) == searchLimit {
				continue
			}
			seen[g.UniverseID] = true
			games = append(games, g)
		}
	}
	c.addMedia(games)
	return games, nil
}

// addMedia fills icon, thumbnail and release date in place. A game whose
// images cannot be read keeps whatever was known before.
func (c *Client) addMedia(lists ...[]Game) {
	c.mediaMu.Lock()
	defer c.mediaMu.Unlock()

	var ids []string
	queued := map[int64]bool{}
	for _, list := range lists {
		for _, g := range list {
			if !queued[g.UniverseID] && time.Since(c.media[g.UniverseID].At) > mediaTTL {
				queued[g.UniverseID] = true
				ids = append(ids, strconv.FormatInt(g.UniverseID, 10))
			}
		}
	}

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		slots = make(chan struct{}, 6)
	)
	update := func(id int64, change func(*media)) {
		mu.Lock()
		defer mu.Unlock()
		m := c.media[id]
		change(&m)
		c.media[id] = m
	}
	run := func(fetch func(string, func(int64, func(*media))), joined string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			fetch(joined, update)
		}()
	}
	for start := 0; start < len(ids); start += mediaChunk {
		joined := strings.Join(ids[start:min(start+mediaChunk, len(ids))], ",")
		run(c.fetchIcons, joined)
		run(c.fetchThumbs, joined)
		run(c.fetchDates, joined)
	}
	wg.Wait()

	now := time.Now()
	for id := range queued {
		m := c.media[id]
		if m.Icon != "" && m.Thumb != "" && m.Created != "" {
			m.At = now
			c.media[id] = m
		}
	}
	for _, list := range lists {
		for i := range list {
			m := c.media[list[i].UniverseID]
			list[i].Icon, list[i].Thumb, list[i].Created = m.Icon, m.Thumb, m.Created
		}
	}
}

type image struct {
	State    string `json:"state"`
	ImageURL string `json:"imageUrl"`
}

func (c *Client) fetchIcons(ids string, update func(int64, func(*media))) {
	var body struct {
		Data []struct {
			TargetID int64 `json:"targetId"`
			image
		} `json:"data"`
	}
	if err := c.get("https://thumbnails.roblox.com/v1/games/icons?returnPolicy=PlaceHolder&size=512x512&format=Png&isCircular=false&universeIds="+ids, &body); err != nil {
		logf("icons: %v", err)
		return
	}
	for _, d := range body.Data {
		if d.State == "Completed" {
			update(d.TargetID, func(m *media) { m.Icon = d.ImageURL })
		}
	}
}

func (c *Client) fetchThumbs(ids string, update func(int64, func(*media))) {
	var body struct {
		Data []struct {
			UniverseID int64   `json:"universeId"`
			Thumbnails []image `json:"thumbnails"`
		} `json:"data"`
	}
	if err := c.get("https://thumbnails.roblox.com/v1/games/multiget/thumbnails?size=768x432&format=Png&countPerUniverse=1&universeIds="+ids, &body); err != nil {
		logf("thumbnails: %v", err)
		return
	}
	for _, d := range body.Data {
		if len(d.Thumbnails) > 0 && d.Thumbnails[0].State == "Completed" {
			update(d.UniverseID, func(m *media) { m.Thumb = d.Thumbnails[0].ImageURL })
		}
	}
}

func (c *Client) fetchDates(ids string, update func(int64, func(*media))) {
	var body struct {
		Data []struct {
			ID      int64  `json:"id"`
			Created string `json:"created"`
		} `json:"data"`
	}
	if err := c.get("https://games.roblox.com/v1/games?universeIds="+ids, &body); err != nil {
		logf("release dates: %v", err)
		return
	}
	for _, d := range body.Data {
		update(d.ID, func(m *media) { m.Created = d.Created })
	}
}

func (c *Client) save() {
	c.mediaMu.Lock()
	defer c.mediaMu.Unlock()
	for id, m := range c.media {
		if time.Since(m.At) > mediaKeep {
			delete(c.media, id)
		}
	}
	if err := writeJSONFile(c.path, cacheFile{Charts: c.charts, Media: c.media}); err != nil {
		logf("cache not saved: %v", err)
	}
}
