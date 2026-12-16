package core_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/core"
)

// A bare '%' in the context prefix makes the Java runtime's
// URI.create reject the joined URL while TS/Go pass it through raw.
// ValidateContext rejects it at generation time like the path
// template check; valid escapes stay legal.
func TestContextBarePercentRejected(t *testing.T) {
	for _, ctx := range []string{"/100%", "/ctx/%zz", "/ctx/%2"} {
		err := core.ValidateContext(ctx)
		if err == nil {
			t.Errorf("context %q: bare %% must be rejected", ctx)
		} else if !strings.Contains(err.Error(), "percent") {
			t.Errorf("context %q: error should mention percent-encoding, got %v", ctx, err)
		}
	}
	for _, ctx := range []string{"/ctx%20", "/100%25", "/api"} {
		if err := core.ValidateContext(ctx); err != nil {
			t.Errorf("context %q: valid percent escape must stay legal, got %v", ctx, err)
		}
	}
}
