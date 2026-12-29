// Package app defines the binary identity, process exit codes and domain errors.
//
// This layer has no dependencies on other internal packages. The CLI, TUI,
// MCP server and config layers all share the same manifest, exit code table
// and structured error type from here.
package app

// ExitCode is a process exit code with a fixed semantic meaning.
type ExitCode int

// Standard process exit codes used across CLI, TUI and MCP modes.
const (
	// ExitSuccess indicates that the operation completed.
	ExitSuccess ExitCode = 0
	// ExitGenericError indicates an unexpected failure without a specific classification.
	ExitGenericError ExitCode = 1
	// ExitUsage indicates invalid arguments, options or subcommand.
	ExitUsage ExitCode = 2
	// ExitConfig indicates settings.toml is missing, invalid or has an unknown key.
	ExitConfig ExitCode = 3
	// ExitCredentials indicates credentials.json is unreadable, master key is missing or credential was not found.
	ExitCredentials ExitCode = 4
	// ExitNetworkOrAPI indicates a network failure or unexpected API response.
	ExitNetworkOrAPI ExitCode = 5
	// ExitNotFound indicates a requested resource does not exist.
	ExitNotFound ExitCode = 6
	// ExitPermission indicates permission denied while reading or writing the file system.
	ExitPermission ExitCode = 7
	// ExitNoTTY indicates the TUI requires an interactive terminal and stdin or stdout is not a TTY.
	ExitNoTTY ExitCode = 8
	// ExitMCP indicates the MCP server failed to start or lost the stdio transport.
	ExitMCP ExitCode = 9
	// ExitServer indicates the web server failed to start.
	ExitServer ExitCode = 10
	// ExitAuth indicates authentication or authorization failed.
	ExitAuth ExitCode = 11
	// ExitInterrupted indicates user input was cancelled or the process was interrupted.
	ExitInterrupted ExitCode = 130
)

// ExitCodeDescription documents a single exit code in the public contract.
type ExitCodeDescription struct {
	Code        ExitCode `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
}

var exitCodeList = []ExitCodeDescription{
	{Code: ExitSuccess, Name: "SUCCESS", Description: "Operation completed."},
	{Code: ExitGenericError, Name: "GENERIC_ERROR", Description: "Unexpected failure without a specific classification."},
	{Code: ExitUsage, Name: "USAGE", Description: "Invalid arguments, options or subcommand."},
	{Code: ExitConfig, Name: "CONFIG", Description: "settings.toml missing, invalid or unknown key."},
	{Code: ExitCredentials, Name: "CREDENTIALS", Description: "credentials.json unreadable, master key missing or credential not found."},
	{Code: ExitNetworkOrAPI, Name: "NETWORK_OR_API", Description: "Network failure or unexpected API response."},
	{Code: ExitNotFound, Name: "NOT_FOUND", Description: "Requested resource does not exist."},
	{Code: ExitPermission, Name: "PERMISSION", Description: "Permission denied on the file system."},
	{Code: ExitNoTTY, Name: "NO_TTY", Description: "The TUI requires an interactive terminal (TTY)."},
	{Code: ExitMCP, Name: "MCP", Description: "The MCP server failed to start or lost the stdio transport."},
	{Code: ExitServer, Name: "SERVER", Description: "The web server failed to start (port in use, invalid host or public URL)."},
	{Code: ExitAuth, Name: "AUTH", Description: "Authentication or authorization failed, or the server still needs its first user."},
	{Code: ExitInterrupted, Name: "INTERRUPTED", Description: "Input cancelled or process interrupted."},
}

// ExitCodeDescriptions returns a copy of all documented exit codes in display order.
func ExitCodeDescriptions() []ExitCodeDescription {
	out := make([]ExitCodeDescription, len(exitCodeList))
	copy(out, exitCodeList)
	return out
}

// ExitCodeName returns the symbolic name of an exit code, or "UNKNOWN".
func ExitCodeName(code ExitCode) string {
	for _, item := range exitCodeList {
		if item.Code == code {
			return item.Name
		}
	}
	return "UNKNOWN"
}
