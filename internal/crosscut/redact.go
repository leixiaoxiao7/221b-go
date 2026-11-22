package crosscut

import (
	"regexp"
	"strings"
)

var (
	// accountPattern matches bank account numbers (10-20 digits)
	accountPattern = regexp.MustCompile(`\b\d{10,20}\b`)

	// phonePattern matches phone numbers in various formats
	phonePattern = regexp.MustCompile(`\b\d{3}[-.]?\d{4}[-.]?\d{4}\b`)

	// emailPattern matches email addresses
	emailPattern = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Z|a-z]{2,}\b`)

	// idCardPattern matches ID card numbers (varies by region)
	idCardPattern = regexp.MustCompile(`\b[A-Z0-9]{8,18}\b`)
)

// RedactPII redacts personally identifiable information from text.
// Use this before logging user-provided content.
func RedactPII(text string) string {
	text = accountPattern.ReplaceAllString(text, "[ACCOUNT]")
	text = phonePattern.ReplaceAllString(text, "[PHONE]")
	text = emailPattern.ReplaceAllString(text, "[EMAIL]")
	return text
}

// RedactAccount redacts account numbers specifically.
func RedactAccount(account string) string {
	if len(account) < 4 {
		return "[REDACTED]"
	}
	// Show last 4 digits
	return strings.Repeat("*", len(account)-4) + account[len(account)-4:]
}

// RedactName redacts personal names, showing only first character.
func RedactName(name string) string {
	if len(name) == 0 {
		return ""
	}
	if len(name) == 1 {
		return "*"
	}
	return string(name[0]) + strings.Repeat("*", len(name)-1)
}

// SafeLog returns a sanitized version of data safe for logging.
// Implements common PII redaction patterns.
func SafeLog(data map[string]any) map[string]any {
	safe := make(map[string]any)

	piiFields := map[string]bool{
		"account":      true,
		"account_no":   true,
		"phone":        true,
		"email":        true,
		"name":         true,
		"full_name":    true,
		"id_no":        true,
		"card_no":      true,
		"passport":     true,
	}

	for k, v := range data {
		lowerKey := strings.ToLower(k)
		if piiFields[lowerKey] {
			if str, ok := v.(string); ok {
				safe[k] = RedactAccount(str)
			} else {
				safe[k] = "[REDACTED]"
			}
		} else {
			safe[k] = v
		}
	}

	return safe
}
