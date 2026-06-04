// Package output centralizes how the CLI renders results and errors.
//
// Agentic-CLI principle (P2/PRA2): output is deterministic and machine
// readable by default. When stdout is not a TTY (piped, redirected, or driven
// by an AI agent) we emit JSON/NDJSON — never colored, never localized,
// never pretty-printed beyond a trailing newline. A human on a terminal gets
// readable text. COORD_OUTPUT overrides the auto-detection in both directions.
package output

import (
	"encoding/json"
	"fmt"
	"os"

	"golang.org/x/term"
)

type Mode int

const (
	Auto Mode = iota
	JSON
	Human
)

var Current = Auto

func init() {
	switch os.Getenv("COORD_OUTPUT") {
	case "json":
		Current = JSON
	case "human":
		Current = Human
	default:
		if term.IsTerminal(int(os.Stdout.Fd())) {
			Current = Human
		} else {
			Current = JSON
		}
	}
}

func IsJSON() bool { return Current == JSON }

// PrintJSON writes a single JSON object to stdout with a trailing newline.
func PrintJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

// Print/Println emit only in human mode — JSON consumers never see these.
func Print(format string, a ...any) {
	if Current == Human {
		fmt.Printf(format, a...)
	}
}

func Println(a ...any) {
	if Current == Human {
		fmt.Println(a...)
	}
}

func Green(s string) { Print("\033[32m%s\033[0m\n", s) }

// CodedError is satisfied by any error that carries a stable code and an
// optional HTTP status. EmitError uses it to produce branchable error
// envelopes (PRA8).
type CodedError interface {
	error
	ErrorCode() string
	HTTPStatus() int
}

// EmitError writes a structured error to stdout (JSON mode) or stderr (human
// mode). If err implements CodedError its stable code and HTTP status are
// included so an agent can branch on the code rather than parse prose.
func EmitError(err error) {
	code := "unknown"
	status := 0
	msg := err.Error()

	var coded CodedError
	if asCodedError(err, &coded) {
		code = coded.ErrorCode()
		status = coded.HTTPStatus()
		msg = coded.Error()
		// Strip the "code: " prefix from Error() for cleaner display.
		if len(code) > 0 && len(msg) > len(code)+2 && msg[:len(code)+2] == code+": " {
			msg = msg[len(code)+2:]
		}
	}

	if IsJSON() {
		entry := map[string]any{"ok": false, "error": msg, "code": code}
		if status > 0 {
			entry["status"] = status
		}
		PrintJSON(entry)
	} else {
		fmt.Fprintf(os.Stderr, "\033[31mError:\033[0m %s\n", msg)
	}
}

// asCodedError unwraps the error chain looking for a CodedError. We use a
// manual loop instead of errors.As to keep this package leaf-level.
func asCodedError(err error, target *CodedError) bool {
	for err != nil {
		if ce, ok := err.(CodedError); ok {
			*target = ce
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
