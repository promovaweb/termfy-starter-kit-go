// Domain error carrying an exit code and structured details.
//
// Every expected failure is returned as *app.Error with a code from
// exitcodes.go. The CLI entry layer turns it into a text or JSON message and
// exits with that code. Errors of any other type fall back to GENERIC_ERROR.
package app

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// Error is a domain error with a process exit code and optional safe details.
type Error struct {
	Code    ExitCode
	Message string
	Details map[string]any
}

// ErrorJSON is the stable JSON representation used by the --json error envelope.
type ErrorJSON struct {
	Code    ExitCode       `json:"code"`
	Name    string         `json:"name"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Error implements the standard error interface.
func (e *Error) Error() string {
	return e.Message
}

// ToJSON converts the error into its stable JSON envelope payload.
func (e *Error) ToJSON() ErrorJSON {
	out := ErrorJSON{
		Code:    e.Code,
		Name:    ExitCodeName(e.Code),
		Message: e.Message,
	}
	if len(e.Details) > 0 {
		out.Details = e.Details
	}
	return out
}

// NewError creates a domain error with an optional details map.
func NewError(code ExitCode, message string, details ...map[string]any) *Error {
	var d map[string]any
	if len(details) > 0 {
		d = details[0]
	}
	return &Error{Code: code, Message: message, Details: d}
}

// ErrUsage creates a USAGE (exit code 2) error.
func ErrUsage(message string, details ...map[string]any) *Error {
	return NewError(ExitUsage, message, details...)
}

// ErrConfig creates a CONFIG (exit code 3) error.
func ErrConfig(message string, details ...map[string]any) *Error {
	return NewError(ExitConfig, message, details...)
}

// ErrCredentials creates a CREDENTIALS (exit code 4) error.
func ErrCredentials(message string, details ...map[string]any) *Error {
	return NewError(ExitCredentials, message, details...)
}

// ErrNetwork creates a NETWORK_OR_API (exit code 5) error.
func ErrNetwork(message string, details ...map[string]any) *Error {
	return NewError(ExitNetworkOrAPI, message, details...)
}

// ErrNotFound creates a NOT_FOUND (exit code 6) error.
func ErrNotFound(message string, details ...map[string]any) *Error {
	return NewError(ExitNotFound, message, details...)
}

// ErrPermission creates a PERMISSION (exit code 7) error.
func ErrPermission(message string, details ...map[string]any) *Error {
	return NewError(ExitPermission, message, details...)
}

// ErrNoTTY creates a NO_TTY (exit code 8) error.
func ErrNoTTY(message string) *Error {
	return NewError(ExitNoTTY, message)
}

// ErrMCP creates an MCP (exit code 9) error.
func ErrMCP(message string, details ...map[string]any) *Error {
	return NewError(ExitMCP, message, details...)
}

// ErrServer creates a SERVER (exit code 10) error.
func ErrServer(message string, details ...map[string]any) *Error {
	return NewError(ExitServer, message, details...)
}

// ErrAuth creates an AUTH (exit code 11) error.
func ErrAuth(message string, details ...map[string]any) *Error {
	return NewError(ExitAuth, message, details...)
}

// ErrInterrupted creates an INTERRUPTED (exit code 130) error.
func ErrInterrupted(message string) *Error {
	if message == "" {
		message = "Operation interrupted."
	}
	return NewError(ExitInterrupted, message)
}

// AsError extracts an *app.Error from any error, returning nil if absent.
func AsError(err error) *Error {
	var target *Error
	if errors.As(err, &target) {
		return target
	}
	return nil
}

// ClassifyFSError converts a file-system error into an *app.Error.
// EACCES and EPERM become PERMISSION; ENOENT becomes NOT_FOUND; any other
// error receives the provided fallback exit code.
func ClassifyFSError(err error, fallback ExitCode, context string) *Error {
	if err == nil {
		return nil
	}
	if appErr := AsError(err); appErr != nil {
		return appErr
	}
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
		return NewError(ExitPermission, fmt.Sprintf("%s: permission denied (%s).", context, err.Error()))
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOENT) {
		return NewError(ExitNotFound, fmt.Sprintf("%s: path not found (%s).", context, err.Error()))
	}
	return NewError(fallback, fmt.Sprintf("%s: %s", context, err.Error()))
}
