package auth

import (
	"strings"
	"testing"
)

func TestSignupProblem(t *testing.T) {
	ok := input{Type: "retail", Name: "n", Address: "a", HolderName: "h", HolderAddress: "a",
		Slug: "test-1", Email: "a@b.com", Phone: "9812345678", Password: "1234567890"}
	if got := signupProblem(ok); got != "" {
		t.Fatal(got)
	}
	bad := ok
	bad.Slug = "test_pharmacy_1"
	if got := signupProblem(bad); !strings.HasPrefix(got, "Web address name") {
		t.Fatal(got)
	}
}
