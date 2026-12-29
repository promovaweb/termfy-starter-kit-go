// Binary entry point.
//
// Dispatch rule:
//  1. no arguments and an interactive terminal -> open the TUI;
//  2. no arguments and no TTY -> print help and exit with code 2;
//  3. with arguments -> run the CLI (including `mcp` and `tui`).
//
// Every exit goes through os.Exit here with a code from internal/app.
package main

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
)

func main() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGINT)
	go func() {
		<-sigCh
		cli.RunInterruptCleanups()
		os.Exit(int(app.ExitInterrupted))
	}()

	argv := os.Args[1:]
	noArgs := len(argv) == 0
	interactive := cli.IsTTY(os.Stdin) && cli.IsTTY(os.Stdout)

	var code app.ExitCode
	switch {
	case noArgs && interactive:
		code = commands.Run([]string{"tui"})
	case noArgs && !interactive:
		_ = commands.Run([]string{"--help"})
		code = app.ExitUsage
	default:
		code = commands.Run(argv)
	}

	os.Exit(int(code))
}
