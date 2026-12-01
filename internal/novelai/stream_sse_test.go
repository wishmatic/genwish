package novelai

import (
	"encoding/base64"
	"fmt"
	"testing"
)

func sseFinalEvent(t *testing.T, image []byte) string {
	t.Helper()

	return fmt.Sprintf(`event: final
data: {"event_type":"final","image":"%s"}

`, base64.StdEncoding.EncodeToString(image))
}
