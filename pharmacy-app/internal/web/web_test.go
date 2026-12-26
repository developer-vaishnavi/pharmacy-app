package web

import "testing"

func TestSlug(t *testing.T) {
	for host, want := range map[string]string{
		"test-a.localhost:8080": "test-a",
		"TEST-A.localhost":      "test-a",
		"localhost:8080":        "",
		"app.localhost":         "",
		"a.b.localhost":         "",
		"test-a.evil.com":       "",
	} {
		if got := Slug(host, "localhost"); got != want {
			t.Errorf("Slug(%q) = %q, want %q", host, got, want)
		}
	}
}
