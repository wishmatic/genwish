package booru

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAliasTarget(t *testing.T) {
	t.Run("follows and terminates", func(t *testing.T) {
		aliases := map[string]string{
			"dickgirl": "futanari",
			"loop_a":   "loop_b",
			"loop_b":   "loop_a",
		}

		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.Path, "/tag_aliases.json") {
				t.Errorf("unexpected path %q", r.URL.Path)

				return
			}

			antecedent := r.URL.Query().Get("search[antecedent_name]")
			consequent, ok := aliases[antecedent]

			if !ok || antecedent == "futanari" {
				_, _ = w.Write([]byte(`[]`))

				return
			}

			_, _ = fmt.Fprintf(
				w, `[{"antecedent_name":"%s","consequent_name":"%s"}]`, antecedent, consequent,
			)
		})

		target, aliased, err := client.AliasTarget(context.Background(), "dickgirl")
		if err != nil {
			t.Fatalf("AliasTarget() error: %v", err)
		}

		if !aliased || target != "futanari" {
			t.Errorf("AliasTarget(dickgirl) = %q aliased %v, want futanari", target, aliased)
		}

		looped, aliased, err := client.AliasTarget(context.Background(), "loop_a")
		if err != nil {
			t.Fatalf("AliasTarget() error: %v", err)
		}

		if !aliased || looped != "loop_b" {
			t.Errorf("AliasTarget(loop_a) = %q aliased %v, want a terminating answer", looped, aliased)
		}

		if _, aliased, err := client.AliasTarget(context.Background(), "futanari"); err != nil ||
			aliased {
			t.Errorf("AliasTarget(futanari) aliased %v error %v, want not aliased", aliased, err)
		}
	})
}

func TestImplicationPage(t *testing.T) {
	t.Run("maps the page rows", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.Path, "/tag_implications.json") {
				t.Errorf("unexpected path %q", r.URL.Path)

				return
			}

			_, _ = w.Write(
				[]byte(
					`[{"antecedent_name":"a","consequent_name":"b"},{"antecedent_name":"","consequent_name":"c"}]`,
				),
			)
		})

		relations, err := client.ImplicationPage(context.Background(), 1, 1000)
		if err != nil {
			t.Fatalf("ImplicationPage() error: %v", err)
		}

		if len(relations) != 1 || relations[0] != (Implication{Antecedent: "a", Consequent: "b"}) {
			t.Errorf("relations = %+v, want only the complete row", relations)
		}
	})
}

func TestImplications(t *testing.T) {
	t.Run("sorts implications", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.Path, "/tag_implications.json") {
				t.Errorf("unexpected path %q", r.URL.Path)

				return
			}

			_, _ = w.Write([]byte(`[
			{"antecedent_name":"futanari_pov","consequent_name":"pov"},
			{"antecedent_name":"futanari_pov","consequent_name":"futanari"}
		]`))
		})

		got, err := client.Implications(context.Background(), "futanari_pov")
		if err != nil {
			t.Fatalf("Implications() error: %v", err)
		}

		if len(got) != 2 || got[0] != "futanari" || got[1] != "pov" {
			t.Errorf("implications = %v, want [futanari pov]", got)
		}
	})
}

func TestFindTag(t *testing.T) {
	client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"name":"futanari","category":0,"post_count":52264}]`))
	})

	tag, found, err := client.FindTag(context.Background(), "Futanari")
	if err != nil {
		t.Fatalf("FindTag() error: %v", err)
	}

	if !found || tag.Name != "futanari" || tag.Count != 52264 || tag.Category != CategoryGeneral {
		t.Fatalf("tag = %+v found = %v, want the canonical row", tag, found)
	}

	t.Run("reports a missing tag", func(t *testing.T) {
		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[]`))
		})

		if _, found, err := client.FindTag(context.Background(), "no_such_tag"); err != nil || found {
			t.Fatalf("FindTag() = found %v error %v, want not found and no error", found, err)
		}
	})

	t.Run("sends the exact name", func(t *testing.T) {
		log := &requestLog{}

		client := newTestClient(t, 100, func(w http.ResponseWriter, r *http.Request) {
			log.record(r.URL.Query())
			_, _ = w.Write([]byte(`[]`))
		})

		if _, _, err := client.FindTag(context.Background(), "Blue Hair"); err != nil {
			t.Fatalf("FindTag() error: %v", err)
		}

		if got := log.at(0).Get("search[name]"); got != "blue_hair" {
			t.Errorf("search[name] = %q, want blue_hair", got)
		}
	})
}
