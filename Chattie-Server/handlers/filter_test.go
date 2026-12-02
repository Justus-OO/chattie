package handlers

import (
	"strings"
	"testing"
)

func TestMaskSocialInfo(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantFlagged bool
		wantParts   []string
	}{
		{
			name:        "social platform and handle",
			input:       "Find me on Instagram at @sample.person",
			wantFlagged: true,
			wantParts:   []string{"***", "[REDACTED SOCIAL HANDLE]"},
		},
		{
			name:        "social link",
			input:       "https://t.me/sampleuser",
			wantFlagged: true,
			wantParts:   []string{"[REDACTED SOCIAL LINK]"},
		},
		{
			name:        "Kenyan international phone number",
			input:       "Call me at +254 712 345 678",
			wantFlagged: true,
			wantParts:   []string{"[REDACTED NUMBER]"},
		},
		{
			name:        "email address",
			input:       "Email me at person@example.com",
			wantFlagged: true,
			wantParts:   []string{"[REDACTED CONTACT]"},
		},
		{
			name:        "standalone social handle",
			input:       "My username is @sample.person",
			wantFlagged: true,
			wantParts:   []string{"[REDACTED SOCIAL HANDLE]"},
		},
		{
			name:        "ordinary conversation",
			input:       "I like reading and hiking",
			wantFlagged: false,
			wantParts:   []string{"I like reading and hiking"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, flagged := MaskSocialInfo(test.input)
			if flagged != test.wantFlagged {
				t.Fatalf("MaskSocialInfo flagged = %v, want %v", flagged, test.wantFlagged)
			}
			for _, part := range test.wantParts {
				if !strings.Contains(got, part) {
					t.Fatalf("MaskSocialInfo() = %q, want it to contain %q", got, part)
				}
			}
		})
	}
}

func TestModerateChatText(t *testing.T) {
	tests := []struct {
		name        string
		role        string
		contentMode string
		direct      bool
		input       string
		wantFlagged bool
		wantPart    string
	}{
		{
			name:        "persona profanity is filtered even in mature mode",
			role:        "persona",
			contentMode: "mature",
			input:       "That is fucking awful",
			wantFlagged: true,
			wantPart:    "***",
		},
		{
			name:        "client direct message contact is filtered",
			role:        "client",
			contentMode: "general",
			direct:      true,
			input:       "Email me at person@example.com",
			wantFlagged: true,
			wantPart:    "[REDACTED CONTACT]",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, flagged, _ := moderateChatText(test.role, test.contentMode, test.direct, test.input)
			if flagged != test.wantFlagged {
				t.Fatalf("moderateChatText flagged = %v, want %v", flagged, test.wantFlagged)
			}
			if !strings.Contains(got, test.wantPart) {
				t.Fatalf("moderateChatText() = %q, want it to contain %q", got, test.wantPart)
			}
		})
	}
}
