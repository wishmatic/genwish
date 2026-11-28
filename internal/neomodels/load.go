package neomodels

import (
	"fmt"
	"os"
	"sort"

	"github.com/wishmatic/genwish/internal/yamlutil"
)

type Registry map[string]Model

type file struct {
	Neo map[string]Model `yaml:"neo"`
}

func Load(path string) (Registry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return Parse(data)
}

func Parse(data []byte) (Registry, error) {
	var decoded file

	if err := yamlutil.Decode(data, &decoded); err != nil {
		return nil, err
	}

	registry := Registry(decoded.Neo)

	for _, id := range registry.IDs() {
		model, _ := registry.Get(id)
		if err := model.Validate(); err != nil {
			return nil, fmt.Errorf("neo.%s: %w", id, err)
		}
	}

	return registry, nil
}

func (r Registry) Get(id string) (Model, bool) {
	model, ok := r[id]

	return model, ok
}

// Match finds a model by its id, or else by its checkpoint filename.
func (r Registry) Match(idOrCheckpoint string) (Model, bool) {
	id, ok := r.IDFor(idOrCheckpoint)
	if !ok {
		return Model{}, false
	}

	return r[id], true
}

// IDFor finds the id of a model by its id or checkpoint filename.
func (r Registry) IDFor(idOrCheckpoint string) (string, bool) {
	if _, ok := r[idOrCheckpoint]; ok {
		return idOrCheckpoint, true
	}

	for _, id := range r.IDs() {
		if r[id].Checkpoint == idOrCheckpoint {
			return id, true
		}
	}

	return "", false
}

func (r Registry) IDs() []string {
	ids := make([]string, 0, len(r))

	for id := range r {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	return ids
}
