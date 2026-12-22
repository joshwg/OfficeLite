// Tests of the account's light or dark mode and dark mode's colors: the
// API that stores them, and the pages that hand them to static/theme.js.

package server

import (
	"net/http"
	"strings"
	"testing"
)

// TestAppearance checks that a user's mode is "" until set, that a set
// mode and colors are sent back and put in their pages (and only theirs),
// that they follow the user to another browser, and that bad modes and
// colors are refused.
func TestAppearance(t *testing.T) {
	f := newFixture(t)
	ann := f.browser(t)
	f.login(t, ann, "ann")
	if code, body := f.call(t, ann, http.MethodGet, "/api/appearance", ""); code != http.StatusOK || !strings.Contains(body, `"mode":""`) {
		t.Fatalf("before choosing: %d %s", code, body)
	}
	_, home := f.get(t, ann, "/")
	if !strings.Contains(home, `data-account=""`) || !strings.Contains(home, "data-ask") {
		t.Errorf("home page before choosing doesn't ask:\n%s", home)
	}
	if code, body := f.call(t, ann, http.MethodPut, "/api/appearance", `{"mode":"dark","darkPage":"#10203a","darkText":""}`); code != http.StatusNoContent {
		t.Fatalf("PUT dark: %d %s", code, body)
	}
	for _, bad := range []string{`{"mode":"night"}`, `{"mode":""}`, `not json`,
		`{"mode":"dark","darkPage":"navy"}`, `{"mode":"dark","darkText":"#FFF"}`} {
		if code, _ := f.call(t, ann, http.MethodPut, "/api/appearance", bad); code != http.StatusBadRequest {
			t.Errorf("PUT %s: status %d, want 400", bad, code)
		}
	}

	// Another browser of ann's gets ann's setting, in the pages and the
	// API, the color as stored: upper case.
	other := f.browser(t)
	f.login(t, other, "ann")
	if _, body := f.call(t, other, http.MethodGet, "/api/appearance", ""); !strings.Contains(body, `"mode":"dark"`) ||
		!strings.Contains(body, `"darkPage":"#10203A"`) || !strings.Contains(body, `"darkText":""`) {
		t.Errorf("other browser's API: %s", body)
	}
	for _, path := range []string{"/", "/account", "/word"} {
		if _, page := f.get(t, other, path); !strings.Contains(page, `data-account="dark"`) || !strings.Contains(page, `data-dark-page="#10203A"`) {
			t.Errorf("%s doesn't carry ann's setting", path)
		}
	}
	if _, page := f.get(t, other, "/account"); !strings.Contains(page, `name="dark-page"`) {
		t.Error("the Account page has no dark mode colors")
	}

	// Root's pages don't: the mode is per account.
	root := f.browser(t)
	f.login(t, root, "root")
	if _, page := f.get(t, root, "/"); !strings.Contains(page, `data-account=""`) {
		t.Error("root's home page carries ann's mode")
	}
	// Logged out, there is no account mode at all.
	if _, page := f.get(t, f.browser(t), "/login"); strings.Contains(page, "data-account") {
		t.Error("the login page carries an account mode")
	}
	if code, _ := f.call(t, f.browser(t), http.MethodPut, "/api/appearance", `{"mode":"light"}`); code != http.StatusUnauthorized {
		t.Errorf("PUT logged out: status %d, want 401", code)
	}
}
