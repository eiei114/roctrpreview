package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeRoblox answers like the public APIs: every chart holds games 1 and 2.
func fakeRoblox(rawURL string, out any) error {
	body := ""
	switch {
	case strings.Contains(rawURL, "get-sort-content"):
		body = `{"games":[{"universeId":1,"name":"Old","playerCount":10},{"universeId":2,"name":"New","playerCount":5}]}`
	case strings.Contains(rawURL, "/games/icons"):
		body = `{"data":[{"targetId":1,"state":"Completed","imageUrl":"icon1"},{"targetId":2,"state":"Pending","imageUrl":""}]}`
	case strings.Contains(rawURL, "/multiget/thumbnails"):
		body = `{"data":[{"universeId":1,"thumbnails":[{"state":"Completed","imageUrl":"thumb1"}]},{"universeId":2,"thumbnails":[]}]}`
	case strings.Contains(rawURL, "games.roblox.com/v1/games"):
		body = `{"data":[{"id":1,"created":"2020-01-01T00:00:00Z"},{"id":2,"created":"2026-01-01T00:00:00Z"}]}`
	case strings.Contains(rawURL, "omni-search"):
		body = `{"searchResults":[{"contents":[{"universeId":1,"name":"Old"}]},{"contents":[{"universeId":1,"name":"Old"},{"contentId":9}]}]}`
	default:
		return errors.New("unexpected URL " + rawURL)
	}
	return json.Unmarshal([]byte(body), out)
}

func testClient(t *testing.T) *Client {
	c := newClient(t.TempDir())
	c.get = fakeRoblox
	return c
}

func TestChartsCarryImagesAndReleaseDate(t *testing.T) {
	charts, err := testClient(t).Charts(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, sort := range sorts {
		games := charts.Charts[sort]
		if len(games) != 2 || games[0].Icon != "icon1" || games[0].Thumb != "thumb1" || games[1].Created != "2026-01-01T00:00:00Z" {
			t.Fatalf("%s: %+v", sort, games)
		}
	}
}

func TestChartsCacheUntilFresh(t *testing.T) {
	c := testClient(t)
	calls := 0
	c.get = func(u string, out any) error {
		if strings.Contains(u, "get-sort-content") && strings.HasSuffix(u, "top-trending") {
			calls++
		}
		return fakeRoblox(u, out)
	}
	for _, fresh := range []bool{false, false, true} {
		if _, err := c.Charts(fresh); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("fetched %d times, want 2", calls)
	}
}

func TestOutageKeepsPreviousGamesAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	c := newClient(dir)
	c.get = fakeRoblox
	first, err := c.Charts(false)
	if err != nil {
		t.Fatal(err)
	}

	c = newClient(dir)
	c.get = func(string, any) error { return errors.New("offline") }
	again, err := c.Charts(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Failed) != len(sorts) || again.Charts["top-trending"][0].Icon != "icon1" || !again.FetchedAt.Equal(first.FetchedAt) {
		t.Fatalf("%+v", again)
	}
}

func TestOneFailedChartDoesNotHideTheOthers(t *testing.T) {
	c := testClient(t)
	c.get = func(u string, out any) error {
		if strings.HasSuffix(u, "sortId=top-revisited") {
			return errors.New("down")
		}
		return fakeRoblox(u, out)
	}
	charts, err := c.Charts(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(charts.Failed) != 1 || charts.Charts["top-revisited"] == nil || len(charts.Charts["top-trending"]) != 2 {
		t.Fatalf("%+v", charts)
	}
}

func TestSearchDropsDuplicatesAndNonGames(t *testing.T) {
	games, err := testClient(t).Search("old")
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 || games[0].Icon != "icon1" {
		t.Fatalf("%+v", games)
	}
}

func TestEveryPageAssetIsEmbedded(t *testing.T) {
	handler := newHandler(testClient(t))
	for _, path := range []string{"/", "/style.css", "/app.js", "/lineup.js", "/favicon.svg", "/template-icon.svg", "/template-thumbnail.svg", "/api/health", "/api/charts", "/api/search?q=old"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}
