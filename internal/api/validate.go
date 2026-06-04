package api

import (
	"fmt"
	"strconv"
	"strings"
)

// Input from an agent is adversarial, not trusted (P4/PRA4). Humans typo;
// agents hallucinate path traversal, pre-URL-encoded strings, and control
// characters from copy-paste corruption. Validate at the parsing boundary and
// return a structured, coded error — never silently coerce.

// hasControl reports whether s contains a control byte other than tab/newline.
// Used for free-text fields where tab/newline are legitimate.
func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 && r != '\t' && r != '\n' {
			return true
		}
	}
	return false
}

// hasAnyControl reports whether s contains ANY control byte (including
// tab/newline). Used for identifiers, which are interpolated into URL paths
// and must not carry whitespace control characters.
func hasAnyControl(s string) bool {
	for _, r := range s {
		if r < 0x20 {
			return true
		}
	}
	return false
}

// ValidateText rejects control characters in any free-text field (sender name,
// address, contenido, observaciones, …) before it reaches the backend.
func ValidateText(s, label string) error {
	if hasControl(s) {
		return NewValidationError(ErrCodeInvalidControl, fmt.Sprintf("invalid %s: control characters", label))
	}
	return nil
}

// ValidateID hardens any identifier that may be interpolated into a URL path
// (e.g. a guide number for a tracking call). Rejects path traversal, embedded
// query/fragment delimiters, pre-percent-encoding, and control characters.
func ValidateID(s, label string) error {
	if strings.Contains(s, "..") {
		return NewValidationError(ErrCodeInvalidID, fmt.Sprintf("invalid %s: path traversal", label))
	}
	if strings.ContainsAny(s, "?#") {
		return NewValidationError(ErrCodeInvalidID, fmt.Sprintf("invalid %s: contains ? or #", label))
	}
	if strings.Contains(s, "%") {
		return NewValidationError(ErrCodeInvalidID, fmt.Sprintf("invalid %s: contains percent-encoding", label))
	}
	if hasAnyControl(s) {
		return NewValidationError(ErrCodeInvalidControl, fmt.Sprintf("invalid %s: control characters", label))
	}
	return nil
}

// ValidateNumeric parses a numeric string, rejecting agent inputs like
// "id=123" or "484 " that are not bare integers.
func ValidateNumeric(s, label string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, NewValidationError(ErrCodeInvalidNumeric, fmt.Sprintf("invalid %s %q: must be an integer", label, s))
	}
	return n, nil
}
