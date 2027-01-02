package auth

import (
	"errors"
	"net/mail"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost says how much work it takes to compute a hash. Each +1 doubles
// the time: 12 takes about 200-300 ms, nothing for a login and a lot for
// someone who wants to try millions of stolen passwords.
const bcryptCost = 12

const (
	minPasswordLength = 8
	// bcrypt only looks at the first 72 bytes; with more, Go returns an error.
	maxPasswordLength = 72
)

// HashPassword turns the password into a bcrypt hash to store in the database.
// bcrypt generates a random salt and puts it inside the same text, so two
// users with the same password end up with different hashes.
func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// passwordMatches compares a password with its hash. bcrypt reads the salt and
// the cost from the hash itself.
func passwordMatches(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// dummyHash is used when the email does not exist: we still compare against
// something, so the login takes the same time whether the email exists or not.
// If we answered faster when it does not exist, timing the response would
// reveal which emails are registered. sync.OnceValue computes it only once,
// the first time.
var dummyHash = sync.OnceValue(func() string {
	h, err := HashPassword("password-nobody-has")
	if err != nil {
		panic(err) // only fails if the cost is invalid: a programming error
	}
	return h
})

// ValidatePassword checks the length. It returns a problem code, or "" if it
// is fine.
func ValidatePassword(p string) string {
	switch {
	case len([]rune(p)) < minPasswordLength:
		return "password_too_short" // fewer than 8 characters
	case len(p) > maxPasswordLength:
		return "password_too_long" // more than 72 bytes
	}
	return ""
}

// ErrInvalidEmail is returned when the text does not look like an email.
var ErrInvalidEmail = errors.New("not a valid email")

// NormalizeEmail trims spaces, lowercases and checks that it is a plain email
// (ana@company.com, without a name or <>).
func NormalizeEmail(email string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e {
		return "", ErrInvalidEmail
	}
	return e, nil
}

// PasswordMatches compares a password with its hash for other modules (the
// console). An empty hash (no such account) is compared against dummyHash,
// so the answer takes the same time either way.
func PasswordMatches(hash, password string) bool {
	if hash == "" {
		passwordMatches(dummyHash(), password)
		return false
	}
	return passwordMatches(hash, password)
}
