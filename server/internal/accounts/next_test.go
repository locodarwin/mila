package accounts

import "testing"

// A page to go to after an organization sign-in is a path on this site,
// never one a browser would follow elsewhere (the app's safeNext has
// the same rule).
func TestSafeNextPath(t *testing.T) {
	for raw, want := range map[string]string{
		"":                        "/",
		"/upcoming":               "/upcoming",
		"/settings/security?x=1":  "/settings/security?x=1",
		"/wiki?page=1#part":       "/wiki?page=1#part",
		"/desktop?challenge=x":    "/desktop?challenge=x",
		"/a/../upcoming":          "/",
		"/projects/":              "/projects/",
		"/search?q=a\\b":          "/search?q=a\\b",
		"//evil.example/x":        "/",
		"/\\evil.example":         "/",
		"/\\/evil.example":        "/",
		"https://evil.example":    "/",
		"javascript:alert(1)":     "/",
		"/\t/evil.example/login":  "/",
		"/\r/evil.example/login":  "/",
		"/\n/evil.example/login":  "/",
		"/a/..//evil.example/x":   "/",
		"/.//evil.example":        "/",
		"/x/%2e%2e//evil.example": "/",
		"/a\\..\\\\evil.example":  "/",
	} {
		if got := safeNextPath(raw); got != want {
			t.Errorf("safeNextPath(%q) = %q, want %q", raw, got, want)
		}
	}
}
