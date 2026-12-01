package booru

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/wishmatic/genwish/internal/fetch"
)

type noopLimiter struct{}

func (noopLimiter) Wait(context.Context) error { return nil }

type requestLog struct {
	mu    sync.Mutex
	calls []url.Values
}

func (l *requestLog) record(query url.Values) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.calls = append(l.calls, query)
}

func (l *requestLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.calls)
}

func (l *requestLog) at(index int) url.Values {
	l.mu.Lock()
	defer l.mu.Unlock()

	if index >= len(l.calls) {
		return url.Values{}
	}

	return l.calls[index]
}

func newTestClient(t *testing.T, maxLimit int, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	httpClient, err := fetch.New(
		fetch.Config{BaseURL: server.URL, UserAgent: "test", Limiter: noopLimiter{}},
	)
	if err != nil {
		t.Fatalf("fetch.New() error: %v", err)
	}

	return New(Config{BaseURL: server.URL, MaxLimit: maxLimit, HTTP: httpClient})
}

func tagNames(count int) []string {
	names := make([]string, 0, count)

	for i := range count {
		names = append(names, fmt.Sprintf("blue_tag_%02d", i))
	}

	return names
}

// serveTagPage answers a tag listing request the way Danbooru does: the requested page of the
// requested size, with counts falling as the index rises and an empty page once the names run out.
func serveTagPage(w http.ResponseWriter, r *http.Request, names []string) {
	page := intParam(r, "page", 1)
	limit := intParam(r, "limit", 20)

	start := min((page-1)*limit, len(names))
	end := min(start+limit, len(names))

	items := make([]string, 0, end-start)

	for i := start; i < end; i++ {
		items = append(
			items,
			fmt.Sprintf(`{"name":%q,"category":0,"post_count":%d}`, names[i], 100000-i),
		)
	}

	_, _ = fmt.Fprintf(w, "[%s]", strings.Join(items, ","))
}

func intParam(r *http.Request, name string, fallback int) int {
	value, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || value < 1 {
		return fallback
	}

	return value
}

func TestSearchTags(t *testing.T) {
	t.Run("sends categories", func(t *testing.T) {
		log := &requestLog{}

		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			log.record(r.URL.Query())
			_, _ = w.Write([]byte(`[]`))
		})

		query := TagQuery{
			Search:     "piss",
			Limit:      5,
			Categories: []TagCategory{CategoryGeneral, CategoryArtist},
		}

		if _, err := client.SearchTags(context.Background(), query); err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if got := log.at(0).Get("search[category]"); got != "0,1" {
			t.Errorf("search[category] = %q, want 0,1", got)
		}
	})

	t.Run("omits category when unset", func(t *testing.T) {
		log := &requestLog{}

		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			log.record(r.URL.Query())
			_, _ = w.Write([]byte(`[]`))
		})

		if _, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "piss", Limit: 5},
		); err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if _, ok := log.at(0)["search[category]"]; ok {
			t.Errorf("search[category] was sent for an unfiltered search")
		}
	})

	t.Run("withholds the zero count tail", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[
			{"name":"real_a","category":0,"post_count":10},
			{"name":"real_b","category":0,"post_count":5},
			{"name":"real_c","category":0,"post_count":3},
			{"name":"junk_compound","category":0,"post_count":0},
			{"name":"junk_more","category":0,"post_count":0}
		]`))
		})

		page, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "real", Limit: 5, MinCount: 1},
		)
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if len(page.Tags) != 3 || page.Tags[0].Name != "real_a" || page.Tags[2].Name != "real_c" {
			t.Fatalf("tags = %+v, want the three rows at or above the floor", page.Tags)
		}

		if page.Withheld != 2 || page.WithheldBest != 0 {
			t.Errorf("withheld = %d best = %d, want 2 and 0", page.Withheld, page.WithheldBest)
		}

		if page.More {
			t.Error("More = true, want false once the floor drops the listing")
		}
	})

	t.Run("returns the zero count tail when the floor is zero", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[
			{"name":"real_a","category":0,"post_count":10},
			{"name":"junk_compound","category":0,"post_count":0}
		]`))
		})

		page, err := client.SearchTags(context.Background(), TagQuery{Search: "real", Limit: 5})
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if len(page.Tags) != 2 || page.Tags[1].Name != "junk_compound" || page.Tags[1].Count != 0 {
			t.Fatalf("tags = %+v, want the zero-count row included without a floor", page.Tags)
		}

		if page.Withheld != 0 {
			t.Errorf("withheld = %d, want none at a zero floor", page.Withheld)
		}
	})

	t.Run("orders equal counts by name", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[
			{"name":"charlie","category":0,"post_count":5},
			{"name":"alpha","category":0,"post_count":5},
			{"name":"bravo","category":0,"post_count":5}
		]`))
		})

		page, err := client.SearchTags(context.Background(), TagQuery{Search: "blue", Limit: 3})
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		want := []string{"alpha", "bravo", "charlie"}

		if len(page.Tags) != len(want) {
			t.Fatalf("tags = %+v, want %d", page.Tags, len(want))
		}

		for i, name := range want {
			if page.Tags[i].Name != name {
				t.Errorf("tags[%d] = %q, want %q", i, page.Tags[i].Name, name)
			}
		}
	})

	t.Run("matched when offset runs past the end", func(t *testing.T) {
		client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
			serveTagPage(w, r, tagNames(3))
		})

		page, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "blue", Offset: 10, Limit: 5},
		)
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if len(page.Tags) != 0 || !page.Matched || page.More {
			t.Errorf("page = %+v, want an empty window that still reports a match", page)
		}
	})

	t.Run("offset within range is not past end", func(t *testing.T) {
		client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
			serveTagPage(w, r, tagNames(30))
		})

		page, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "blue", Offset: 5, Limit: 5},
		)
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if len(page.Tags) != 5 || page.Tags[0].Name != "blue_tag_05" || !page.Matched {
			t.Errorf("page = %+v, want a normal window at offset 5", page)
		}
	})

	t.Run("unmatched at a non zero offset", func(t *testing.T) {
		var calls atomic.Int64

		client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			_, _ = w.Write([]byte(`[]`))
		})

		page, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "qzxwvjklm", Offset: 1000, Limit: 5},
		)
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if page.Matched {
			t.Error("Matched = true, want a genuinely unmatched search even at a large offset")
		}

		if got := calls.Load(); got != 2 {
			t.Errorf("requests = %d, want the offset page plus one probe", got)
		}
	})

	t.Run("unmatched at zero offset makes one request", func(t *testing.T) {
		var calls atomic.Int64

		client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			_, _ = w.Write([]byte(`[]`))
		})

		page, err := client.SearchTags(context.Background(), TagQuery{Search: "qzxwvjklm", Limit: 5})
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if page.Matched {
			t.Error("Matched = true, want a genuinely unmatched search")
		}

		if got := calls.Load(); got != 1 {
			t.Errorf("requests = %d, want no probe at offset zero", got)
		}
	})

	t.Run("sends the expected request", func(t *testing.T) {
		log := &requestLog{}

		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			log.record(r.URL.Query())
			serveTagPage(w, r, tagNames(30))
		})

		page, err := client.SearchTags(context.Background(), TagQuery{Search: "blue_hair", Limit: 25})
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		query := log.at(0)

		if got := query.Get("search[name_matches]"); got != "*blue_hair*" {
			t.Errorf("name_matches = %q, want *blue_hair*", got)
		}

		if got := query.Get("search[order]"); got != "count" {
			t.Errorf("search[order] = %q, want count", got)
		}

		if got := query.Get("limit"); got != "100" {
			t.Errorf("limit = %q, want the page size", got)
		}

		if got := query.Get("page"); got != "" {
			t.Errorf("page = %q, want it absent on the first page", got)
		}

		if len(page.Tags) != 25 || page.Tags[0].Name != "blue_tag_00" || page.Tags[0].Count != 100000 {
			t.Errorf("tags = %+v, want the first 25", page.Tags)
		}

		if !page.More {
			t.Error("More = false, want true with matches past the window")
		}
	})

	t.Run("window spans pages", func(t *testing.T) {
		log := &requestLog{}
		names := tagNames(80)

		client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
			log.record(r.URL.Query())
			serveTagPage(w, r, names)
		})

		page, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "blue", Offset: 30, Limit: 25},
		)
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		want := names[30:55]
		if len(page.Tags) != len(want) {
			t.Fatalf("tags = %d, want %d", len(page.Tags), len(want))
		}

		for i, name := range want {
			if page.Tags[i].Name != name {
				t.Fatalf("tags[%d] = %q, want %q", i, page.Tags[i].Name, name)
			}
		}

		if log.count() != 2 {
			t.Errorf("requests = %d, want 2", log.count())
		}

		if got := log.at(0).Get("page"); got != "2" {
			t.Errorf("first page = %q, want 2", got)
		}

		if got := log.at(1).Get("page"); got != "3" {
			t.Errorf("second page = %q, want 3", got)
		}
	})

	t.Run("more at the boundary", func(t *testing.T) {
		tests := map[string]struct {
			total int
			want  bool
		}{
			"matches continue past the window": {total: 30, want: true},
			"window ends at the last match":    {total: 25, want: false},
		}

		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
					serveTagPage(w, r, tagNames(tt.total))
				})

				page, err := client.SearchTags(
					context.Background(),
					TagQuery{Search: "blue", Limit: 25},
				)
				if err != nil {
					t.Fatalf("SearchTags() error: %v", err)
				}

				if len(page.Tags) != min(tt.total, 25) {
					t.Fatalf("tags = %d, want %d", len(page.Tags), min(tt.total, 25))
				}

				if page.More != tt.want {
					t.Errorf("More = %v, want %v", page.More, tt.want)
				}
			})
		}
	})

	t.Run("past the end", func(t *testing.T) {
		client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
			serveTagPage(w, r, tagNames(5))
		})

		page, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "blue", Offset: 25, Limit: 25},
		)
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		if len(page.Tags) != 0 || page.More {
			t.Errorf("page = %+v, want an empty final window", page)
		}
	})

	t.Run("rejects empty search", func(t *testing.T) {
		client := newTestClient(t, 25, func(w http.ResponseWriter, r *http.Request) {
			t.Error("the client made a request for an empty search")
		})

		if _, err := client.SearchTags(
			context.Background(),
			TagQuery{Search: "  ", Limit: 25},
		); err == nil {
			t.Fatal("SearchTags() error = nil, want an error")
		}
	})

	t.Run("surfaces the Danbooru error message", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"success":false,"error":"Error","message":"Invalid search: nope"}`))
		})

		_, err := client.SearchTags(context.Background(), TagQuery{Search: "x", Limit: 5})
		if err == nil {
			t.Fatal("SearchTags() error = nil, want an error")
		}

		if err.Error() != "danbooru: Invalid search: nope" {
			t.Errorf("error = %q, want just the message", err.Error())
		}
	})

	t.Run("keeps untranslatable failures", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<html>forbidden</html>"))
		})

		_, err := client.SearchTags(context.Background(), TagQuery{Search: "blue_eyes", Limit: 5})
		if err == nil {
			t.Fatal("SearchTags() error = nil, want an error")
		}

		var httpErr *fetch.HTTPError
		if !errors.As(err, &httpErr) {
			t.Fatalf("error = %v, want the *HTTPError preserved", err)
		}

		if strings.Contains(err.Error(), "message") {
			t.Errorf("error = %q, want no fabricated message", err.Error())
		}
	})

	t.Run("maps and drops empty names", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[
			{"name":"","category":0,"post_count":14115639},
			{"name":"Blue Eyes","category":0,"post_count":900},
			{"name":"somebody","category":1,"post_count":500},
			{"name":"a_series","category":3,"post_count":400},
			{"name":"someone","category":4,"post_count":300},
			{"name":"highres","category":5,"post_count":200}
		]`))
		})

		page, err := client.SearchTags(context.Background(), TagQuery{Search: "blue", Limit: 10})
		if err != nil {
			t.Fatalf("SearchTags() error: %v", err)
		}

		want := []Tag{
			{Name: "blue_eyes", Category: CategoryGeneral, Count: 900},
			{Name: "somebody", Category: CategoryArtist, Count: 500},
			{Name: "a_series", Category: CategoryCopyright, Count: 400},
			{Name: "someone", Category: CategoryCharacter, Count: 300},
			{Name: "highres", Category: CategoryMeta, Count: 200},
		}

		if len(page.Tags) != len(want) {
			t.Fatalf("tags = %+v, want %d with the empty name dropped", page.Tags, len(want))
		}

		for i, tag := range want {
			got := page.Tags[i]

			if got.Name != tag.Name || got.Category != tag.Category || got.Count != tag.Count {
				t.Errorf("tags[%d] = %+v, want %+v", i, got, tag)
			}
		}
	})

	t.Run("only authenticates when both are set", func(t *testing.T) {
		tests := map[string]struct {
			login, key         string
			wantLogin, wantKey bool
		}{
			"both":       {login: "me", key: "secret", wantLogin: true, wantKey: true},
			"login only": {login: "me"},
			"key only":   {key: "secret"},
			"neither":    {},
		}

		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				log := &requestLog{}

				server := httptest.NewServer(
					http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						log.record(r.URL.Query())
						_, _ = w.Write([]byte(`[]`))
					}),
				)
				t.Cleanup(server.Close)

				httpClient, err := fetch.New(fetch.Config{BaseURL: server.URL, Limiter: noopLimiter{}})
				if err != nil {
					t.Fatalf("fetch.New() error: %v", err)
				}

				client := New(
					Config{
						BaseURL:  server.URL,
						Login:    tt.login,
						APIKey:   tt.key,
						MaxLimit: 10,
						HTTP:     httpClient,
					},
				)

				if _, err := client.SearchTags(
					context.Background(),
					TagQuery{Search: "x", Limit: 1},
				); err != nil {
					t.Fatalf("SearchTags() error: %v", err)
				}

				query := log.at(0)

				if (query.Get("login") != "") != tt.wantLogin ||
					(query.Get("api_key") != "") != tt.wantKey {
					t.Errorf(
						"login=%q api_key=%q, want login=%v key=%v",
						query.Get("login"),
						query.Get("api_key"),
						tt.wantLogin,
						tt.wantKey,
					)
				}
			})
		}
	})

	t.Run("reports a typed body error", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		})

		_, err := client.SearchTags(context.Background(), TagQuery{Search: "blue", Limit: 5})
		if err == nil {
			t.Fatal("SearchTags() error = nil, want an error")
		}

		var bodyErr *fetch.BodyError
		if !errors.As(err, &bodyErr) {
			t.Fatalf("error = %v, want a typed *fetch.BodyError", err)
		}

		if !strings.Contains(err.Error(), "danbooru") || !strings.Contains(err.Error(), "/tags.json") ||
			!strings.Contains(err.Error(), "non-JSON") {
			t.Errorf("error = %q, want it to name the client, path, and non-JSON body", err)
		}
	})
}
