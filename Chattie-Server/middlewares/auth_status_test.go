package middlewares

import "testing"

func TestIsAccountBannedIsCaseInsensitiveAndTrimmed(t *testing.T) {
	for _, status := range []string{"banned", "BANNED", " Banned "} {
		if !isAccountBanned(status) {
			t.Errorf("isAccountBanned(%q) = false, want true", status)
		}
	}
	for _, status := range []string{"active", "suspended", ""} {
		if isAccountBanned(status) {
			t.Errorf("isAccountBanned(%q) = true, want false", status)
		}
	}
}
