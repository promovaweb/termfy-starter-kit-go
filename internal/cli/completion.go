// Standalone shell completion script generator backed by the command registry.
//
// Generates pure Bash, native Zsh (compdef + compadd, without bashcompinit)
// and Fish completion scripts covering nested subcommands, global and local
// options, and enum values for options and positional arguments.
package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// CompletionShell identifies a supported shell for completion scripts.
type CompletionShell string

// Supported completion shells.
const (
	ShellBash CompletionShell = "bash"
	ShellZsh  CompletionShell = "zsh"
	ShellFish CompletionShell = "fish"
)

// CompletionShells returns the accepted shell names in order.
func CompletionShells() []string {
	return []string{string(ShellBash), string(ShellZsh), string(ShellFish)}
}

type completionState struct {
	id       string
	command  *Command
	options  []OptionDefinition
	children []completionChild
}

type completionChild struct {
	name string
	id   string
}

type completionOptionEntry struct {
	state  string
	name   string
	option OptionDefinition
}

type completionTransition struct {
	key string
	id  string
}

type completionSuggestion struct {
	id    string
	words []string
}

type completionArgEntry struct {
	key      string
	values   []string
	variadic bool
}

var funcNameSanitizeRe = regexp.MustCompile(`[^a-zA-Z0-9_]`)

func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// GenerateCompletion builds a standalone completion script for the given shell.
func GenerateCompletion(root *Command, shell CompletionShell) string {
	var states []*completionState

	var visit func(cmd *Command, inherited []OptionDefinition) string
	visit = func(cmd *Command, inherited []OptionDefinition) string {
		id := strconv.Itoa(len(states))
		var opts []OptionDefinition
		for _, o := range inherited {
			if !o.Hidden {
				opts = append(opts, o)
			}
		}
		for _, o := range cmd.Options {
			if !o.Hidden {
				opts = append(opts, o)
			}
		}
		st := &completionState{
			id:      id,
			command: cmd,
			options: opts,
		}
		states = append(states, st)

		var rec []OptionDefinition
		for _, o := range opts {
			if o.Recursive {
				rec = append(rec, o)
			}
		}
		for _, child := range cmd.Subcommands {
			if child.Hidden {
				continue
			}
			childID := visit(child, rec)
			names := append([]string{child.Name}, child.Aliases...)
			for _, n := range names {
				st.children = append(st.children, completionChild{name: n, id: childID})
			}
		}
		return id
	}

	visit(root, GlobalOptions())

	fnName := "_complete_" + funcNameSanitizeRe.ReplaceAllString(root.Name, "_")

	var options []completionOptionEntry
	var transitions []completionTransition
	var suggestions []completionSuggestion
	var arguments []completionArgEntry

	for _, s := range states {
		var words []string
		for _, c := range s.children {
			transitions = append(transitions, completionTransition{key: s.id + ":" + c.name, id: c.id})
			words = append(words, c.name)
		}
		for _, o := range s.options {
			names := append([]string{o.Name}, o.Aliases...)
			for _, n := range names {
				options = append(options, completionOptionEntry{state: s.id, name: n, option: o})
				words = append(words, n)
			}
		}
		suggestions = append(suggestions, completionSuggestion{id: s.id, words: words})
		for idx, a := range s.command.Arguments {
			arguments = append(arguments, completionArgEntry{
				key:      fmt.Sprintf("%s:%d", s.id, idx),
				values:   a.Values,
				variadic: a.Variadic,
			})
		}
	}

	if shell == ShellFish {
		lines := []string{
			"# Completion for " + root.Name,
			"function " + fnName,
			"  set -l tokens (commandline -opc)",
			"  set -l current (commandline -ct)",
			"  set -l state 0",
			"  set -l position 0",
			"  set -l pending ''",
			"  set -l ended 0",
			"  for token in $tokens[2..-1]",
			`    if test -n "$pending"`,
			"      set pending ''",
			"      continue",
			"    end",
			"    if test $ended = 0",
			`      if test "$token" = --`,
			"        set ended 1",
			"        continue",
			"      end",
			`      switch "$state:$token"`,
		}
		for _, o := range options {
			if o.option.Argument != nil {
				k := shellQuote(o.state + ":" + o.name)
				lines = append(lines, fmt.Sprintf("        case %s\n          set pending %s\n          continue", k, k))
			}
		}
		lines = append(lines,
			"      end",
			"      if string match -q -- '-*' $token",
			"        continue",
			"      end",
			`      switch "$state:$token"`,
		)
		for _, t := range transitions {
			lines = append(lines, fmt.Sprintf("        case %s\n          set state %s\n          set position 0\n          continue", shellQuote(t.key), t.id))
		}
		lines = append(lines,
			"      end",
			"    end",
			"    set position (math $position + 1)",
			"  end",
			"  set -l prefix ''",
			"  if test $ended = 0; and string match -q -- '--*=*' $current",
			"    set -l parts (string split -m 1 = -- $current)",
			`    set pending "$state:$parts[1]"`,
			`    set prefix "$parts[1]="`,
			"  end",
			`  if test -n "$pending"`,
			"    switch $pending",
		)
		for _, o := range options {
			if o.option.Argument != nil {
				var valLines []string
				for _, v := range o.option.Argument.Values {
					valLines = append(valLines, fmt.Sprintf(`        printf '%%s%%s\n' "$prefix" %s`, shellQuote(v)))
				}
				lines = append(lines, fmt.Sprintf("      case %s\n%s", shellQuote(o.state+":"+o.name), strings.Join(valLines, "\n")))
			}
		}
		lines = append(lines,
			"    end",
			"    return",
			"  end",
			"  if test $ended = 0",
			"    switch $state",
		)
		for _, s := range suggestions {
			quoted := make([]string, len(s.words))
			for i, w := range s.words {
				quoted[i] = shellQuote(w)
			}
			lines = append(lines, fmt.Sprintf("      case %s\n        printf '%%s\\n' %s", s.id, strings.Join(quoted, " ")))
		}
		lines = append(lines,
			"    end",
			"  end",
			`  switch "$state:$position"`,
		)
		for _, a := range arguments {
			if len(a.values) > 0 {
				quoted := make([]string, len(a.values))
				for i, v := range a.values {
					quoted[i] = shellQuote(v)
				}
				lines = append(lines, fmt.Sprintf("    case %s\n      printf '%%s\\n' %s", shellQuote(a.key), strings.Join(quoted, " ")))
			}
		}
		lines = append(lines,
			"  end",
			"end",
			fmt.Sprintf("complete -c %s -f -a '(%s)'", shellQuote(root.Name), fnName),
			"",
		)
		return strings.Join(lines, "\n")
	}

	lines := []string{"# Completion for " + root.Name}
	if shell == ShellZsh {
		lines = append(lines,
			"if (( ! $+functions[compdef] )); then",
			"  autoload -Uz compinit",
			"  compinit -D",
			"fi",
		)
	}
	lines = append(lines, fnName+"() {")
	if shell == ShellZsh {
		lines = append(lines,
			"  setopt localoptions ksharrays",
			`  local -a COMP_WORDS=("${words[@]}") COMPREPLY`,
			"  local COMP_CWORD=$((CURRENT - 1))",
		)
	}
	lines = append(lines,
		"  local state=0 position=0 pending='' ended=0 token current prefix='' candidates='' i",
		`  current="${COMP_WORDS[COMP_CWORD]}"`,
		"  COMPREPLY=()",
		"  for ((i=1; i<COMP_CWORD; i++)); do",
		`    token="${COMP_WORDS[i]}"`,
		`    if [[ -n "$pending" ]]; then pending=''; continue; fi`,
		`    if [[ "$ended" = 0 ]]; then`,
		`      if [[ "$token" = -- ]]; then ended=1; continue; fi`,
		`      case "$state:$token" in`,
	)
	for _, o := range options {
		if o.option.Argument != nil {
			k := shellQuote(o.state + ":" + o.name)
			lines = append(lines, fmt.Sprintf("        %s) pending=%s; continue ;;", k, k))
		}
	}
	lines = append(lines,
		"      esac",
		`      [[ "$token" = -* ]] && continue`,
		`      case "$state:$token" in`,
	)
	for _, t := range transitions {
		lines = append(lines, fmt.Sprintf("        %s) state=%s; position=0; continue ;;", shellQuote(t.key), t.id))
	}
	lines = append(lines,
		"      esac",
		"    fi",
		"    ((position+=1))",
		"  done",
		`  if [[ "$ended" = 0 && "$current" = --*=* ]]; then`,
		`    prefix="${current%%=*}="; pending="$state:${current%%=*}"; current="${current#*=}"`,
		"  fi",
		`  if [[ -n "$pending" ]]; then`,
		`    case "$pending" in`,
	)
	for _, o := range options {
		if o.option.Argument != nil {
			k := shellQuote(o.state + ":" + o.name)
			lines = append(lines, fmt.Sprintf("      %s) candidates=%s ;;", k, shellQuote(strings.Join(o.option.Argument.Values, " "))))
		}
	}
	lines = append(lines,
		"    esac",
		"  else",
		`    if [[ "$ended" = 0 ]]; then`,
		`      case "$state" in`,
	)
	for _, s := range suggestions {
		lines = append(lines, fmt.Sprintf("        %s) candidates=%s ;;", s.id, shellQuote(strings.Join(s.words, " "))))
	}
	lines = append(lines,
		"      esac",
		"    fi",
		`    case "$state:$position" in`,
	)
	for _, a := range arguments {
		if len(a.values) > 0 {
			lines = append(lines, fmt.Sprintf(`      %s) candidates="$candidates "%s ;;`, shellQuote(a.key), shellQuote(strings.Join(a.values, " "))))
		}
	}
	lines = append(lines,
		"    esac",
		"  fi",
	)
	if shell == ShellZsh {
		lines = append(lines,
			`  for token in ${(s: :)candidates}; do [[ "$token" = "$current"* ]] && COMPREPLY+=("$prefix$token"); done`,
			"  compadd -Q -a COMPREPLY",
		)
	} else {
		lines = append(lines,
			`  while IFS= read -r token; do [[ "$token" = "$current"* ]] && COMPREPLY+=("$prefix$token"); done < <(compgen -W "$candidates" -- "$current")`,
		)
	}
	lines = append(lines, "}")
	if shell == ShellZsh {
		lines = append(lines, fmt.Sprintf("compdef %s %s", fnName, shellQuote(root.Name)))
	} else {
		lines = append(lines, fmt.Sprintf("complete -F %s %s", fnName, shellQuote(root.Name)))
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}
