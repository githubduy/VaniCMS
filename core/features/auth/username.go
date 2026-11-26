package auth

import "regexp"

// usernameRe is an account name: 3 to 32 letters, digits, dots, dashes or underscores, starting with a letter or digit.
var usernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,31}$`)

// ValidUsername reports whether s can be an account name to log in with.
func ValidUsername(s string) bool { return usernameRe.MatchString(s) }
