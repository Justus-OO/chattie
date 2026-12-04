package handlers

import "testing"

func TestIsKnownDisposableEmail(t *testing.T) {
	tests := []struct {
		email string
		want  bool
	}{
		{email: "person@mailinator.com", want: true},
		{email: "person@sub.mailinator.com", want: true},
		{email: "person@company.example", want: false},
		{email: "invalid-email", want: false},
	}
	for _, test := range tests {
		t.Run(test.email, func(t *testing.T) {
			if got := isKnownDisposableEmail(test.email); got != test.want {
				t.Fatalf("isKnownDisposableEmail(%q) = %v, want %v", test.email, got, test.want)
			}
		})
	}
}

func TestRegistrationInputValidation(t *testing.T) {
	tests := []struct {
		username string
		email    string
		want     bool
	}{
		{username: "user_123", email: "person@example.com", want: true},
		{username: "ab", email: "person@example.com", want: false},
		{username: "user-name", email: "person@example.com", want: false},
		{username: "user_123", email: "Person <person@example.com>", want: false},
		{username: "user_123", email: "invalid-email", want: false},
	}
	for _, test := range tests {
		t.Run(test.username+"_"+test.email, func(t *testing.T) {
			got := isValidUsername(test.username) && isValidEmail(test.email)
			if got != test.want {
				t.Fatalf("registration input validity = %v, want %v", got, test.want)
			}
		})
	}
}

func TestSocialUsernameIsValidAndUnique(t *testing.T) {
	first := socialUsername("Jamie Example")
	second := socialUsername("Jamie Example")
	if !isValidUsername(first) {
		t.Fatalf("social username %q is invalid", first)
	}
	if first == second {
		t.Fatalf("expected generated usernames to be unique, got %q twice", first)
	}
}
