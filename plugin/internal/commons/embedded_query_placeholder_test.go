package commons_test

import (
	"testing"

	"github.com/jinganix/webpb/plugin/internal/commons"
)

func TestEmbeddedQueryPlaceholderRejected(t *testing.T) {
	for _, u := range []string{"/x?q=pre{v}post", "/x?q={v}post", "/x?q=pre{v}", "/x?{v}=1"} {
		if _, err := commons.Of(u); err == nil {
			t.Fatalf("%s: embedded query placeholder must be rejected", u)
		}
	}
	for _, u := range []string{"/x?q={v}", "/x?={v}", "/x/{v}?q={w}", "/x?debug", "/x?a=1"} {
		if _, err := commons.Of(u); err != nil {
			t.Fatalf("%s: valid template rejected: %v", u, err)
		}
	}
}
