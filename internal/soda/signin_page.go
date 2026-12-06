package soda

import (
	_ "embed"
	"encoding/json"
	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"html"
	"strings"
)

//go:embed signin.html
var loginPage string

// signInHTML 只插入本次注册的设备 ID 与本地翻译；JSON 编码转义 HTML 特殊字符。
func signInHTML(device loginDevice) string {
	raw, _ := json.Marshal(device)
	texts := map[string]string{
		"The Soda Music sign-in service is unavailable": i18n.T("The Soda Music sign-in service is unavailable"),
		"The Soda Music sign-in response is too large":  i18n.T("The Soda Music sign-in response is too large"),
		"not provided": i18n.T("not provided"),
		"The official Soda Music sign-in component timed out":                      i18n.T("The official Soda Music sign-in component timed out"),
		"Could not load the official Soda Music sign-in component":                 i18n.T("Could not load the official Soda Music sign-in component"),
		"Invalid Soda Music verification address":                                  i18n.T("Invalid Soda Music verification address"),
		"This Soda Music verification address is not supported":                    i18n.T("This Soda Music verification address is not supported"),
		"This Soda Music security challenge needs an unsupported component (2046)": i18n.T("This Soda Music security challenge needs an unsupported component (2046)"),
		"Soda Music security verification was canceled or timed out":               i18n.T("Soda Music security verification was canceled or timed out"),
		"Soda Music": i18n.T("Soda Music"),
		"Complete the official Soda Music security verification in this window": i18n.T("Complete the official Soda Music security verification in this window"),
		"Soda Music still requires verification. Please try again later (2046)": i18n.T("Soda Music still requires verification. Please try again later (2046)"),
		"Security verification completed. Waiting for scan confirmation…":       i18n.T("Security verification completed. Waiting for scan confirmation…"),
		"Invalid Soda Music sign-in page origin":                                i18n.T("Invalid Soda Music sign-in page origin"),
		"Could not initialize the official Soda Music sign-in component":        i18n.T("Could not initialize the official Soda Music sign-in component"),
		"The official Soda Music sign-in component did not initialize in time":  i18n.T("The official Soda Music sign-in component did not initialize in time"),
		"Could not initialize the Soda Music browser session":                   i18n.T("Could not initialize the Soda Music browser session"),
		"Could not register the Soda Music browser session":                     i18n.T("Could not register the Soda Music browser session"),
		"QR code request":                                                      i18n.T("QR code request"),
		"Soda Music returned an invalid QR code":                               i18n.T("Soda Music returned an invalid QR code"),
		"Scan with the Soda Music app and confirm on your phone":               i18n.T("Scan with the Soda Music app and confirm on your phone"),
		"scan confirmation":                                                    i18n.T("scan confirmation"),
		"Verifying the Soda Music account…":                                    i18n.T("Verifying the Soda Music account…"),
		"Scanned. Please confirm in the Soda Music app":                        i18n.T("Scanned. Please confirm in the Soda Music app"),
		"The Soda Music QR code is no longer valid. Please sign in again":      i18n.T("The Soda Music QR code is no longer valid. Please sign in again"),
		"The Soda Music QR code expired. Please sign in again":                 i18n.T("The Soda Music QR code expired. Please sign in again"),
		"Soda Music sign-in was not completed. Close the window and try again": i18n.T("Soda Music sign-in was not completed. Close the window and try again"),
		"Sign in to Soda Music":                                                i18n.T("Sign in to Soda Music"),
		"Connecting to the official Soda Music sign-in component…":             i18n.T("Connecting to the official Soda Music sign-in component…"),
		"Soda Music sign-in QR code":                                           i18n.T("Soda Music sign-in QR code"),
		"Soda Music rejected this sign-in request":                             i18n.T("Soda Music rejected this sign-in request"),
	}
	messages, _ := json.Marshal(texts)
	return strings.NewReplacer("/*DEVICE*/null", string(raw), "/*MESSAGES*/{}", string(messages),
		"{{TITLE}}", html.EscapeString(texts["Sign in to Soda Music"]),
		"{{STATUS}}", html.EscapeString(texts["Connecting to the official Soda Music sign-in component…"]),
		"{{QR}}", html.EscapeString(texts["Soda Music sign-in QR code"])).Replace(loginPage)
}
