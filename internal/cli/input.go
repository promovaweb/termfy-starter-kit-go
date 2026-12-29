// Reading secrets and confirmations from the terminal or stdin.
//
// ReadSecret hides typing when stdin is a TTY (via golang.org/x/term) and
// reads the first line of stdin otherwise. Confirm asks a yes/no question on
// a TTY and returns the fallback otherwise. Neither function logs secrets.
package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"golang.org/x/term"
)

var (
	interruptMu       sync.Mutex
	interruptCleanups = map[int]func(){}
	interruptSeq      int
)

// OnInterrupt registers a cleanup function invoked if the process exits on
// SIGINT, and returns an unregister function to defer once the protected
// section finishes.
func OnInterrupt(fn func()) func() {
	interruptMu.Lock()
	interruptSeq++
	id := interruptSeq
	interruptCleanups[id] = fn
	interruptMu.Unlock()
	return func() {
		interruptMu.Lock()
		delete(interruptCleanups, id)
		interruptMu.Unlock()
	}
}

// RunInterruptCleanups invokes all active interrupt cleanup callbacks.
func RunInterruptCleanups() {
	interruptMu.Lock()
	fns := make([]func(), 0, len(interruptCleanups))
	for _, fn := range interruptCleanups {
		fns = append(fns, fn)
	}
	interruptCleanups = map[int]func(){}
	interruptMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// IsTTY reports whether f is connected to an interactive terminal.
func IsTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// ReadStdin reads all data from r as UTF-8 text.
func ReadStdin(r io.Reader) (string, error) {
	if r == nil {
		return "", nil
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// FirstLine returns the first line from text, stripping trailing CR/LF.
func FirstLine(text string) string {
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		text = text[:idx]
	}
	return strings.TrimSuffix(text, "\r")
}

// ReadSecret reads a secret without echo on a TTY, or from the first line of stdin.
func ReadSecret(label string, stdin *os.File, stderr io.Writer) (string, error) {
	if !IsTTY(stdin) {
		raw, err := ReadStdin(stdin)
		if err != nil {
			return "", app.ErrUsage("No value received on stdin. Send the secret as one line.")
		}
		line := FirstLine(raw)
		if len(line) == 0 {
			return "", app.ErrUsage("No value received on stdin. Send the secret as one line.")
		}
		return line, nil
	}

	if stderr != nil {
		_, _ = fmt.Fprintf(stderr, "%s: ", label)
	}
	fd := int(stdin.Fd())
	if oldState, stateErr := term.GetState(fd); stateErr == nil {
		unregister := OnInterrupt(func() {
			_ = term.Restore(fd, oldState)
			if stderr != nil {
				_, _ = fmt.Fprintln(stderr)
			}
		})
		defer unregister()
	}
	raw, err := term.ReadPassword(fd)
	if stderr != nil {
		_, _ = fmt.Fprintln(stderr)
	}
	if err != nil {
		return "", app.ErrInterrupted("Input cancelled.")
	}
	return string(raw), nil
}

// Confirm asks a yes/no question on a TTY; off a TTY it returns fallback.
func Confirm(question string, fallback bool, stdin *os.File, stderr io.Writer) bool {
	if !IsTTY(stdin) {
		return fallback
	}
	hint := "[y/N]"
	if fallback {
		hint = "[Y/n]"
	}
	if stderr != nil {
		_, _ = fmt.Fprintf(stderr, "%s %s ", question, hint)
	}
	scanner := bufio.NewScanner(stdin)
	if !scanner.Scan() {
		return fallback
	}
	answer := strings.TrimSpace(scanner.Text())
	if answer == "" {
		return fallback
	}
	return strings.HasPrefix(strings.ToLower(answer), "y")
}
