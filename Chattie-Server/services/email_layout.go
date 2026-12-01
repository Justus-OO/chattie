package services

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"strings"
)

func renderEmailLayout(subject, bodyHTML string) (string, error) {
	appURL, err := resolveEmailActionURL("/")
	if err != nil {
		return "", fmt.Errorf("resolve email app URL: %w", err)
	}

	logoURL := strings.TrimSpace(os.Getenv("EMAIL_LOGO_URL"))
	if logoURL == "" {
		logoURL = strings.TrimRight(appURL, "/") + "/favicon.svg"
	} else {
		parsedLogoURL, err := url.Parse(logoURL)
		if err != nil ||
			(parsedLogoURL.Scheme != "https" && parsedLogoURL.Scheme != "http") ||
			parsedLogoURL.Host == "" ||
			parsedLogoURL.User != nil {
			return "", fmt.Errorf("EMAIL_LOGO_URL must be an absolute HTTP(S) URL")
		}
	}

	return strings.NewReplacer(
		"__EMAIL_SUBJECT__", html.EscapeString(subject),
		"__EMAIL_BODY__", bodyHTML,
		"__EMAIL_APP_URL__", html.EscapeString(appURL),
		"__EMAIL_LOGO_URL__", html.EscapeString(logoURL),
	).Replace(chattieEmailLayout), nil
}

const chattieEmailLayout = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <meta name="supported-color-schemes" content="light dark">
  <title>__EMAIL_SUBJECT__</title>
  <style>
    @media only screen and (max-width: 600px) {
      .email-shell { padding: 18px 10px !important; }
      .email-card { border-radius: 18px !important; }
      .email-content { padding: 26px 22px !important; }
      .email-footer { padding: 20px 14px !important; }
    }
    @media (prefers-color-scheme: dark) {
      .email-page { background-color: #17131f !important; }
      .email-card { background-color: #241e30 !important; border-color: #403650 !important; }
      .email-content, .email-content h1, .email-content h2, .email-content strong { color: #f7f2ff !important; }
      .email-content p, .email-content li, .email-content td { color: #ded5eb !important; }
      .email-content a { color: #d3baff !important; }
      .email-content .email-eyebrow { color: #c4a4ff !important; }
      .email-content .email-button { background-color: #b89aff !important; color: #211532 !important; }
      .email-content .email-code { background-color: #30263e !important; border-color: #7d62a5 !important; color: #f7f2ff !important; }
      .email-footer, .email-footer a { color: #b6a9c8 !important; }
    }
    .email-content h1 { margin:0 0 16px; color:#292238; font-size:26px; line-height:1.25; letter-spacing:-.4px; }
    .email-content h2 { margin:26px 0 10px; color:#292238; font-size:17px; line-height:1.35; }
    .email-content p { margin:0 0 16px; color:#554b63; }
    .email-content .email-eyebrow { margin:0 0 10px; color:#7140bd; font-size:10px; font-weight:800; letter-spacing:1.5px; }
    .email-content ul, .email-content ol { padding-left:22px; color:#554b63; }
    .email-content a { color:#7140bd; }
    .email-content a.email-button, .email-content .email-button {
      display:inline-block; margin:4px 0 12px; padding:12px 20px; border-radius:999px;
      background-color:#863bff; color:#ffffff !important; font-size:14px; font-weight:700;
      line-height:1.2; text-decoration:none;
    }
    .email-content .email-code {
      margin:22px 0; padding:18px 22px; border:1px dashed #9a72d0; border-radius:14px;
      background-color:#f6f0ff; color:#33234a; font-family:Courier New,monospace;
      font-size:30px; font-weight:800; letter-spacing:7px; text-align:center;
    }
    .email-content .email-details { width:100%; border-collapse:collapse; margin:18px 0; }
    .email-content .email-details td { padding:9px 0; border-bottom:1px solid #eee8f5; color:#554b63; }
    .email-content .email-details td:last-child { text-align:right; font-weight:700; color:#292238; }
  </style>
</head>
<body class="email-page" style="margin:0;padding:0;background-color:#f5f1fb;font-family:Arial,Helvetica,sans-serif;color:#292238;">
  <div style="display:none;font-size:1px;color:#f5f1fb;line-height:1px;max-height:0;max-width:0;opacity:0;overflow:hidden;">__EMAIL_SUBJECT__</div>
  <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" class="email-page" style="width:100%;background-color:#f5f1fb;">
    <tr>
      <td align="center" class="email-shell" style="padding:38px 16px;">
        <table role="presentation" width="100%" border="0" cellspacing="0" cellpadding="0" class="email-card" style="width:100%;max-width:600px;background-color:#ffffff;border:1px solid #e8e1f1;border-radius:22px;overflow:hidden;">
          <tr>
            <td align="center" style="padding:26px 24px 20px;">
              <a href="__EMAIL_APP_URL__" style="display:inline-block;color:#33234a;text-decoration:none;font-size:22px;font-weight:800;letter-spacing:-.4px;">
                <img src="__EMAIL_LOGO_URL__" width="38" height="38" alt="Chattie" style="display:inline-block;width:38px;height:38px;vertical-align:middle;border:0;margin-right:9px;">
                <span style="vertical-align:middle;">Chattie</span>
              </a>
            </td>
          </tr>
          <tr>
            <td style="height:4px;background-color:#863bff;background-image:linear-gradient(90deg,#863bff,#47bfff);font-size:0;line-height:0;">&nbsp;</td>
          </tr>
          <tr>
            <td class="email-content" style="padding:36px 42px 38px;color:#292238;font-size:15px;line-height:1.7;">
              __EMAIL_BODY__
            </td>
          </tr>
          <tr>
            <td class="email-footer" style="padding:22px 28px 26px;border-top:1px solid #eee8f5;text-align:center;color:#766c83;font-size:12px;line-height:1.7;">
              <p style="margin:0 0 8px;">Sent with care by <strong>Chattie</strong> · Real conversations, thoughtfully connected.</p>
              <p style="margin:0 0 12px;">Button not opening? Copy and paste this link into your browser:<br>
                <a href="__EMAIL_APP_URL__" style="color:#7140bd;word-break:break-all;text-decoration:underline;">__EMAIL_APP_URL__</a>
              </p>
              <p style="margin:0;">If you did not expect this email, you can safely ignore it.</p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`
