package commons_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/commons"
)

// A '%' that is not a two-hex-digit escape is malformed URL text: the
// Java runtime's URI.create rejects the joined URL while TS fetch and
// Go pass it through raw, so the same template worked on two clients
// and threw on the third. The shared parser rejects it up front;
// valid escapes (%25, %41, %23) stay legal.
func TestBarePercentInPathTemplateRejected(t *testing.T) {
	for _, url := range []string{"/100%/{v}", "/x?q=100%", "/x?q=%2", "/x?q=%zz", "%/x"} {
		if _, err := commons.Of(url); err == nil {
			t.Errorf("template %q: bare %% must be rejected", url)
		} else if !strings.Contains(err.Error(), "percent") {
			t.Errorf("template %q: error should mention percent-encoding, got %v", url, err)
		}
	}
	for _, url := range []string{"/x%23y/{v}", "/x?q=%41", "/%25/{v}", "/x?u=https%3A%2F%2Fa%2Fb"} {
		if _, err := commons.Of(url); err != nil {
			t.Errorf("template %q: valid percent escape must stay legal, got %v", url, err)
		}
	}
}
