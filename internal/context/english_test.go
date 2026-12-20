package context

import (
	"strings"
	"testing"
)

func TestEnglishSubject(t *testing.T) {
	for q, want := range map[string]string{"Where are invalid session tokens handled?": "invalid session tokens", "where is Cache Entry defined": "Cache Entry", "Where is Foo implemented?": "", "Where is Foo called by Bar?": ""} {
		if got := strings.Join(englishSubject(q), " "); got != want {
			t.Errorf("%q: %q", q, got)
		}
	}
}
