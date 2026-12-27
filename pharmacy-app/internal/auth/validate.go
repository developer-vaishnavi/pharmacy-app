package auth

import (
	"net/mail"
	"regexp"
	"strings"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)

// signupProblem names the first wrong field and how to fix it, or returns "".
func signupProblem(in input) string {
	for _, f := range [][2]string{
		{"Pharmacy name", in.Name}, {"Licensed premises address", in.Address},
		{"Licence holder name", in.HolderName}, {"Licence holder address", in.HolderAddress},
	} {
		if strings.TrimSpace(f[1]) == "" {
			return f[0] + " is required."
		}
	}
	switch a, err := mail.ParseAddress(in.Email); {
	case in.Type != "retail" && in.Type != "hospital":
		return "Pharmacy type must be retail or hospital."
	case !slugRe.MatchString(in.Slug):
		return "Web address name must be 3 to 63 small letters, numbers or hyphens, not starting or ending with a hyphen. Example: test-pharmacy-1."
	case in.Slug == "www" || in.Slug == "api" || in.Slug == "admin" || in.Slug == "app":
		return "This web address name is reserved. Choose another."
	case err != nil || a.Address != in.Email:
		return "Email is not valid. Example: name@example.com."
	case !phoneRe.MatchString(in.Phone):
		return "Mobile number must be 10 digits starting with 6, 7, 8 or 9, without +91 or spaces."
	case len(in.Password) < 10:
		return "Password must have at least 10 characters."
	}
	return ""
}
