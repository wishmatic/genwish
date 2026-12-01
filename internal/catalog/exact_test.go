package catalog

import (
	"time"
)

type stubRelations struct {
	byName    map[string][]string
	synonyms  map[string][]string
	canonical map[string]string
}

func (s stubRelations) Implications(name string) []string {
	return s.byName[name]
}

func (s stubRelations) Synonyms(name string) []string {
	return s.synonyms[name]
}

func (s stubRelations) Canonical(name string) (string, bool) {
	target, ok := s.canonical[name]

	return target, ok
}

func (s stubRelations) Ready() bool {
	return true
}

func fixedClock() func() time.Time {
	return func() time.Time { return time.Date(2026, time.September, 24, 12, 0, 0, 0, time.UTC) }
}
