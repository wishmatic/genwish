package catalog

import "testing"

func TestNew(t *testing.T) {
	t.Run("applies default bounds", func(t *testing.T) {
		service := New(&fakeSource{}, Options{})

		if service.opts.MaxLimit != defaultMaxLimit || service.opts.MaxOffset != defaultMaxOffset {
			t.Errorf("bounds = %d/%d, want the defaults", service.opts.MaxLimit, service.opts.MaxOffset)
		}
	})
}
