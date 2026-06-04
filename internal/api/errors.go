package api

import "fmt"

// Error code constants — stable strings an agent can branch on (PRA8).
// The English message may change between versions; the code must not.
const (
	ErrCodeNotAuthenticated = "not_authenticated"  // no credentials and no cached/env token
	ErrCodeTokenExpired     = "token_expired"       // 401 from the API
	ErrCodeAuthFailed       = "auth_failed"         // client_credentials grant rejected
	ErrCodeInvalidID        = "invalid_id_encoding" // ?, #, % in an identifier
	ErrCodeInvalidControl   = "invalid_control_chars"
	ErrCodeInvalidNumeric   = "invalid_numeric"
	ErrCodeInvalidInput     = "invalid_input"        // missing/malformed args or JSON
	ErrCodeMissingField     = "missing_required_field"
	ErrCodeRecaudoRequired  = "recaudo_required"     // RCE (nivelServicio 22) without valorRecaudar/referenciaRecaudo
	ErrCodeRecaudoNotAllowed = "recaudo_not_allowed" // recaudo set on a non-RCE guide
	ErrCodeNetwork          = "network"
	ErrCodeParseResponse    = "parse_response"
	ErrCodeCacheWrite       = "cache_write_failed" // could not persist the token cache
	ErrCodeInvalidConfig    = "invalid_config"     // bad env-provided URL/path
)

// APIError is a structured error with a stable code for agent consumption.
type APIError struct {
	Code    string // Stable identifier (e.g. "http_400", "invalid_id_encoding")
	Message string // Human-readable description
	Status  int    // HTTP status code (0 for client-side errors)
	Wrap    error  // Optional wrapped error
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *APIError) Unwrap() error { return e.Wrap }

// ErrorCode implements the CodedError interface used by output.EmitError.
func (e *APIError) ErrorCode() string { return e.Code }

// HTTPStatus returns the HTTP status, or 0 for client-side errors.
func (e *APIError) HTTPStatus() int { return e.Status }

// NewHTTPError creates an APIError from an HTTP response. The body is
// truncated to 500 bytes for context-window discipline (P5) — enough to
// surface a Coordinadora validation message without flooding the agent.
func NewHTTPError(status int, body string) *APIError {
	if len(body) > 500 {
		body = body[:500] + "..."
	}
	code := fmt.Sprintf("http_%d", status)
	if status == 401 || status == 403 {
		code = ErrCodeTokenExpired
	}
	return &APIError{
		Code:    code,
		Message: body,
		Status:  status,
	}
}

// NewValidationError creates a client-side validation error (no HTTP status).
func NewValidationError(code, message string) *APIError {
	return &APIError{Code: code, Message: message}
}
