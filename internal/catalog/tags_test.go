package catalog

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/booru"
)

type fakeSource struct {
	page  booru.TagPage
	err   error
	calls int
	query booru.TagQuery

	tag          booru.Tag
	found        bool
	findErr      error
	aliasTarget  string
	aliased      bool
	aliasErr     error
	implications []string
	implErr      error
}

func (f *fakeSource) SearchTags(_ context.Context, query booru.TagQuery) (booru.TagPage, error) {
	f.calls++
	f.query = query

	return f.page, f.err
}

func (f *fakeSource) FindTag(_ context.Context, name string) (booru.Tag, bool, error) {
	f.calls++
	f.query = booru.TagQuery{Search: name}

	return f.tag, f.found, f.findErr
}

func (f *fakeSource) AliasTarget(_ context.Context, name string) (string, bool, error) {
	f.calls++
	f.query = booru.TagQuery{Search: name}

	return f.aliasTarget, f.aliased, f.aliasErr
}

func (f *fakeSource) Implications(_ context.Context, name string) ([]string, error) {
	f.calls++
	f.query = booru.TagQuery{Search: name}

	return f.implications, f.implErr
}

func testOptions() Options {
	return Options{MaxLimit: 100, MaxOffset: 1000}
}

func TestTags(t *testing.T) {
	t.Run("exact resolves alias", func(t *testing.T) {
		source := &fakeSource{
			aliasTarget: "futanari",
			aliased:     true,
			tag:         booru.Tag{Name: "futanari", Category: booru.CategoryGeneral, Count: 52264},
			found:       true,
		}

		opts := testOptions()
		opts.Relations = stubRelations{
			byName:    map[string][]string{"futanari": {"futanari"}},
			canonical: map[string]string{"dickgirl": "futanari"},
		}
		opts.Clock = fixedClock()

		result, err := New(
			source,
			opts,
		).Tags(context.Background(), TagsInput{Search: "dickgirl", Exact: true})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusOK || result.AliasOf != "futanari" {
			t.Fatalf("result = %+v, want an ok alias resolution", result)
		}

		if len(result.Tags) != 2 {
			t.Fatalf("tags = %+v, want the alias row and the canonical row", result.Tags)
		}

		alias := result.Tags[0]
		if alias.Name != "dickgirl" || alias.AliasOf != "futanari" || alias.Count != 52264 ||
			alias.Category != booru.CategoryGeneral {
			t.Errorf("alias row = %+v, want the alias carrying the target's count", alias)
		}

		if !alias.CountIsTarget {
			t.Error("count_is_target = false, want the alias row to flag the borrowed count")
		}

		if result.Tags[1].Name != "futanari" || result.Tags[1].AliasOf != "" ||
			result.Tags[1].CountIsTarget {
			t.Errorf("canonical row = %+v, want futanari with its own count", result.Tags[1])
		}
	})

	t.Run("exact not found", func(t *testing.T) {
		result, err := New(
			&fakeSource{},
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "qzxwvjklm", Exact: true})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusExactNotFound || len(result.Tags) != 0 {
			t.Fatalf("result = %+v, want exact_not_found with no tags", result)
		}
	})

	t.Run("exact alias to missing tag still reports alias", func(t *testing.T) {
		source := &fakeSource{aliasTarget: "ghost_tag", aliased: true}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "old_tag", Exact: true})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusOK || result.AliasOf != "ghost_tag" || len(result.Tags) != 1 {
			t.Fatalf("result = %+v, want the alias reported rather than a bare miss", result)
		}

		if result.Tags[0].AliasOf != "ghost_tag" {
			t.Errorf("alias row = %+v, want alias_of ghost_tag", result.Tags[0])
		}
	})

	t.Run("exact unknown when alias lookup fails", func(t *testing.T) {
		source := &fakeSource{aliasErr: errors.New("alias endpoint down")}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "maybe", Exact: true})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusUnknown || len(result.Tags) != 0 {
			t.Fatalf("result = %+v, want unknown, not a definitive miss", result)
		}
	})

	t.Run("exact returns implications", func(t *testing.T) {
		source := &fakeSource{
			tag:          booru.Tag{Name: "futanari_pov", Category: booru.CategoryGeneral, Count: 1427},
			found:        true,
			implications: []string{"futanari", "pov"},
		}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "futanari_pov", Exact: true})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if len(result.Tags) != 1 {
			t.Fatalf("tags = %+v, want one tag", result.Tags)
		}

		got := result.Tags[0].Implications
		if len(got) != 2 || got[0] != "futanari" || got[1] != "pov" {
			t.Errorf("implications = %v, want [futanari pov]", got)
		}
	})

	t.Run("exact prefers the relation index", func(t *testing.T) {
		source := &fakeSource{
			tag:     booru.Tag{Name: "futanari_pov", Count: 1427},
			found:   true,
			implErr: errors.New("the upstream call should not happen"),
		}

		opts := testOptions()
		opts.Relations = stubRelations{byName: map[string][]string{"futanari_pov": {"futanari", "pov"}}}

		result, err := New(
			source,
			opts,
		).Tags(context.Background(), TagsInput{Search: "futanari_pov", Exact: true})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if got := result.Tags[0].Implications; len(got) != 2 {
			t.Errorf("implications = %v, want the indexed pair", got)
		}
	})

	t.Run("exact respects category filter", func(t *testing.T) {
		source := &fakeSource{
			tag:   booru.Tag{Name: "some_artist", Category: booru.CategoryArtist, Count: 10},
			found: true,
		}

		result, err := New(source, testOptions()).Tags(
			context.Background(),
			TagsInput{
				Search:     "some_artist",
				Exact:      true,
				Categories: []booru.TagCategory{booru.CategoryGeneral},
			},
		)
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusExactNotFound {
			t.Errorf(
				"status = %q, want exact_not_found when the category is filtered out",
				result.Status,
			)
		}
	})

	t.Run("substring reports no match", func(t *testing.T) {
		result, err := New(
			&fakeSource{},
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "qzxwvjklm", Limit: 5})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusNoSubstringMatch || len(result.Tags) != 0 {
			t.Fatalf("result = %+v, want no_substring_match", result)
		}
	})

	t.Run("substring enriches from the index", func(t *testing.T) {
		source := &fakeSource{page: booru.TagPage{Tags: []booru.Tag{
			{Name: "futanari_pov", Count: 1427},
			{Name: "solo", Count: 5},
		}}}

		opts := testOptions()
		opts.Relations = stubRelations{byName: map[string][]string{"futanari_pov": {"futanari", "pov"}}}

		result, err := New(
			source,
			opts,
		).Tags(context.Background(), TagsInput{Search: "futanari", Limit: 5})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusOK {
			t.Fatalf("status = %q, want ok", result.Status)
		}

		if got := result.Tags[0].Implications; len(got) != 2 {
			t.Errorf("implications = %v, want the indexed pair", got)
		}

		if result.Tags[1].Implications == nil || len(result.Tags[1].Implications) != 0 {
			t.Errorf("implications = %v, want an empty slice, never nil", result.Tags[1].Implications)
		}
	})

	t.Run("snapshot date", func(t *testing.T) {
		opts := testOptions()
		opts.Clock = fixedClock()

		result, err := New(
			&fakeSource{},
			opts,
		).Tags(context.Background(), TagsInput{Search: "blue", Limit: 5})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.SnapshotDate != "2026-09-24" {
			t.Errorf("snapshot date = %q, want 2026-09-24", result.SnapshotDate)
		}
	})

	t.Run("rejects unknown category", func(t *testing.T) {
		source := &fakeSource{}

		_, err := New(source, testOptions()).Tags(
			context.Background(),
			TagsInput{
				Search:     "blue",
				Limit:      5,
				Categories: []booru.TagCategory{"nonsense"},
			},
		)
		if err == nil {
			t.Fatal("Tags() error = nil, want an unknown category rejected")
		}

		if source.calls != 0 {
			t.Errorf("source calls = %d, want none", source.calls)
		}
	})

	t.Run("passes categories upstream", func(t *testing.T) {
		source := &fakeSource{}

		if _, err := New(source, testOptions()).Tags(
			context.Background(),
			TagsInput{
				Search:     "piss",
				Limit:      5,
				Categories: []booru.TagCategory{booru.CategoryGeneral},
			},
		); err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if len(source.query.Categories) != 1 || source.query.Categories[0] != booru.CategoryGeneral {
			t.Errorf("categories = %v, want [general]", source.query.Categories)
		}
	})

	t.Run("rejects negative min count", func(t *testing.T) {
		source := &fakeSource{}

		_, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "blue", Limit: 5, MinCount: -1})
		if err == nil || !strings.Contains(err.Error(), "min_count") {
			t.Fatalf("Tags() error = %v, want it to name min_count", err)
		}

		if source.calls != 0 {
			t.Errorf("source calls = %d, want none", source.calls)
		}
	})

	t.Run("passes min count upstream", func(t *testing.T) {
		source := &fakeSource{}

		if _, err := New(source, testOptions()).Tags(
			context.Background(),
			TagsInput{Search: "blue", Limit: 5, MinCount: 0},
		); err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if source.query.MinCount != 0 {
			t.Errorf("upstream min count = %d, want 0", source.query.MinCount)
		}
	})

	t.Run("surfaces withheld", func(t *testing.T) {
		source := &fakeSource{page: booru.TagPage{Tags: []booru.Tag{}, Withheld: 1, WithheldBest: 0}}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "ass_grabeye_contact", Limit: 5, MinCount: 1})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusNoSubstringMatch {
			t.Fatalf("status = %q, want no_substring_match", result.Status)
		}

		if result.Withheld != 1 || result.WithheldBest != 0 {
			t.Errorf("withheld = %d best = %d, want 1 and 0", result.Withheld, result.WithheldBest)
		}
	})

	t.Run("offset past end has its own status", func(t *testing.T) {
		source := &fakeSource{
			page: booru.TagPage{Tags: []booru.Tag{}, Matched: true, Withheld: 100, WithheldBest: 0},
		}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "blue hair", Offset: 1000, Limit: 25})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusOffsetPastEnd {
			t.Fatalf("status = %q, want offset_past_end", result.Status)
		}

		if len(result.Tags) != 0 {
			t.Errorf("tags = %+v, want none", result.Tags)
		}
	})

	t.Run("empty at non zero offset and unmatched is no substring match", func(t *testing.T) {
		source := &fakeSource{page: booru.TagPage{}}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "qzxwvjklm", Offset: 500, Limit: 25})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusNoSubstringMatch {
			t.Fatalf(
				"status = %q, want no_substring_match for a genuinely unmatched search",
				result.Status,
			)
		}
	})

	t.Run("empty offset zero and unmatched is no substring match", func(t *testing.T) {
		source := &fakeSource{page: booru.TagPage{}}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "qzxwvjklm", Limit: 25})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Status != StatusNoSubstringMatch {
			t.Fatalf("status = %q, want no_substring_match", result.Status)
		}
	})

	t.Run("substring surfaces synonyms", func(t *testing.T) {
		source := &fakeSource{page: booru.TagPage{Tags: []booru.Tag{{Name: "piss_bottle", Count: 73}}}}

		opts := testOptions()
		opts.Relations = relationsWithSynonyms()

		result, err := New(source, opts).Tags(context.Background(), TagsInput{Search: "piss", Limit: 5})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if len(result.Synonyms) != 2 || result.Synonyms[0] != "pee" || result.Synonyms[1] != "urine" {
			t.Errorf("synonyms = %v, want [pee urine]", result.Synonyms)
		}
	})

	t.Run("synonyms drop names already shown", func(t *testing.T) {
		source := &fakeSource{page: booru.TagPage{Tags: []booru.Tag{{Name: "pee", Count: 14212}}}}

		opts := testOptions()
		opts.Relations = relationsWithSynonyms()

		result, err := New(source, opts).Tags(context.Background(), TagsInput{Search: "piss", Limit: 5})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if len(result.Synonyms) != 1 || result.Synonyms[0] != "urine" {
			t.Errorf("synonyms = %v, want only the name not already returned", result.Synonyms)
		}
	})

	t.Run("without index has no synonyms", func(t *testing.T) {
		source := &fakeSource{}

		result, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "piss", Limit: 5})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.Synonyms == nil || len(result.Synonyms) != 0 {
			t.Errorf("synonyms = %v, want an empty slice", result.Synonyms)
		}
	})

	t.Run("exact uses the index canonical", func(t *testing.T) {
		source := &fakeSource{tag: booru.Tag{Name: "pee", Count: 14212}, found: true}

		opts := testOptions()
		opts.Relations = relationsWithSynonyms()

		result, err := New(
			source,
			opts,
		).Tags(context.Background(), TagsInput{Search: "piss", Exact: true})
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if result.AliasOf != "pee" || len(result.Tags) != 2 || result.Tags[0].Name != "piss" {
			t.Fatalf(
				"result = %+v, want the alias resolved from the index without an upstream call",
				result,
			)
		}

		if source.calls != 1 {
			t.Errorf("source calls = %d, want only the tag lookup", source.calls)
		}
	})

	t.Run("sends the canonical search", func(t *testing.T) {
		tests := map[string]string{
			"blue hair":    "blue_hair",
			"Blue_Hair":    "blue_hair",
			"  blue  hair": "blue_hair",
			"blue*hair":    "blue_hair",
			"blue?hair":    "blue_hair",
			"*blue?%hair*": "blue_hair",
			"50%":          "50",
			"blue_":        "blue",
		}

		for input, want := range tests {
			t.Run(input, func(t *testing.T) {
				source := &fakeSource{}
				service := New(source, testOptions())

				result, err := service.Tags(context.Background(), TagsInput{Search: input, Limit: 5})
				if err != nil {
					t.Fatalf("Tags() error: %v", err)
				}

				if source.query.Search != want {
					t.Errorf("upstream search = %q, want %q", source.query.Search, want)
				}

				if result.Search != want {
					t.Errorf("result search = %q, want %q", result.Search, want)
				}
			})
		}
	})

	t.Run("rejects search with nothing to match", func(t *testing.T) {
		for _, input := range []string{"", "   ", "*", "??", "%%", `\`, "_"} {
			t.Run(input, func(t *testing.T) {
				source := &fakeSource{}
				service := New(source, testOptions())

				_, err := service.Tags(context.Background(), TagsInput{Search: input, Limit: 5})
				if err == nil {
					t.Fatal("Tags() error = nil, want an error")
				}

				if source.calls != 0 {
					t.Errorf("source calls = %d, want none", source.calls)
				}
			})
		}
	})

	t.Run("rejects window out of range", func(t *testing.T) {
		tests := map[string]struct {
			offset, limit int
			wantNamed     string
		}{
			"negative offset": {offset: -1, limit: 5, wantNamed: "offset"},
			"offset too big":  {offset: 1001, limit: 5, wantNamed: "offset"},
			"zero limit":      {offset: 0, limit: 0, wantNamed: "limit"},
			"limit too big":   {offset: 0, limit: 101, wantNamed: "limit"},
		}

		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				source := &fakeSource{}
				service := New(source, testOptions())

				_, err := service.Tags(
					context.Background(),
					TagsInput{Search: "blue", Offset: tt.offset, Limit: tt.limit},
				)
				if err == nil {
					t.Fatal("Tags() error = nil, want an error")
				}

				if !strings.Contains(err.Error(), tt.wantNamed) {
					t.Errorf("error = %q, want it to name %s", err, tt.wantNamed)
				}

				if source.calls != 0 {
					t.Errorf("source calls = %d, want none", source.calls)
				}
			})
		}
	})

	t.Run("passes the window through", func(t *testing.T) {
		source := &fakeSource{page: booru.TagPage{Tags: []booru.Tag{{Name: "blue_hair"}}, More: true}}
		service := New(source, testOptions())

		result, err := service.Tags(
			context.Background(),
			TagsInput{Search: "blue", Offset: 30, Limit: 25},
		)
		if err != nil {
			t.Fatalf("Tags() error: %v", err)
		}

		if source.query.Offset != 30 || source.query.Limit != 25 {
			t.Errorf("upstream window = %d/%d, want 30/25", source.query.Offset, source.query.Limit)
		}

		if !result.More || len(result.Tags) != 1 || result.Tags[0].Name != "blue_hair" {
			t.Errorf("result = %+v, want the provider's page", result)
		}
	})

	t.Run("propagates provider error", func(t *testing.T) {
		source := &fakeSource{err: errors.New("danbooru: boom")}

		_, err := New(
			source,
			testOptions(),
		).Tags(context.Background(), TagsInput{Search: "blue", Limit: 25})
		if err == nil {
			t.Fatal("Tags() error = nil, want an error")
		}

		if !errors.Is(err, source.err) || !strings.Contains(err.Error(), "catalog:") {
			t.Errorf("error = %q, want the provider error wrapped", err)
		}
	})
}
