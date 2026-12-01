package fetch

import "testing"

func TestNewLimiter(t *testing.T) {
	t.Run("applies the defaults", func(t *testing.T) {
		if l := NewLimiter(0, 0); l.Limit() != 1 {
			t.Errorf("Limit() = %v, want 1", l.Limit())
		}

		if l := NewLimiter(5, 2); l.Limit() != 5 || l.Burst() != 2 {
			t.Errorf("Limit() = %v, Burst() = %d, want 5 and 2", l.Limit(), l.Burst())
		}
	})
}
