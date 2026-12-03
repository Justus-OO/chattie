package handlers

import (
	"strings"
	"testing"

	"chattie-backend/repository"
)

func TestPDFTemplatesRenderWithSharedLayout(t *testing.T) {
	tests := []struct {
		name    string
		payload interface{}
	}{
		{name: "user_audit.html", payload: UserAuditReport{}},
		{name: "financial_ledger.html", payload: FinancialLedgerReport{}},
		{name: "security_report.html", payload: SecurityReport{}},
		{name: "moderation_report.html", payload: ModerationReport{}},
		{name: "platform_overview.html", payload: PlatformOverviewReport{}},
		{
			name: "dossier.html",
			payload: map[string]interface{}{
				"Dossier":    &repository.UserDataDossier{},
				"UserID":     "user-1",
				"ExportDate": "2026-12-03",
				"MsgCount":   0,
				"MatchCount": 0,
			},
		},
		{
			name: "after_dark_data_export.html",
			payload: map[string]interface{}{
				"UserID":            "user-1",
				"ExportDate":        "2026-12-03",
				"Profile":           map[string]string{"DisplayName": "", "Username": "", "Status": "", "Location": "", "Bio": "", "Website": ""},
				"ShowExplicit":      false,
				"Discoverable":      false,
				"NotificationEmail": "",
				"NotificationPush":  "",
				"Payments":          []int{},
				"PaymentCount":      0,
				"Ledger":            []int{},
				"LedgerCount":       0,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			html, err := renderPDFHTML(test.name, pdfTemplateDocument{
				Title:       "Template Smoke Test",
				AccountID:   "test-account",
				ExportedAt:  "2026-12-03",
				DocumentRef: "TEST-001",
				Payload:     test.payload,
			})
			if err != nil {
				t.Fatalf("renderPDFHTML returned an error: %v", err)
			}
			for _, expected := range []string{"<svg ", "Template Smoke Test", "test-account", "TEST-001", "Chattie Privacy &amp; Compliance"} {
				if !strings.Contains(html, expected) {
					t.Errorf("rendered template %s does not contain %q", test.name, expected)
				}
			}
		})
	}
}
