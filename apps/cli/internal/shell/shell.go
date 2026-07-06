package shell

import (
	"fmt"
	"io"
	"strings"

	"github.com/chzyer/readline"
	"github.com/spf13/cobra"
)

type Shell struct {
	rootCmd *cobra.Command
	stdin   io.Reader
	stdout  io.Writer
	stderr  io.Writer
}

func NewShell(rootCmd *cobra.Command, stdin io.Reader, stdout, stderr io.Writer) *Shell {
	return &Shell{
		rootCmd: rootCmd,
		stdin:   stdin,
		stdout:  stdout,
		stderr:  stderr,
	}
}

func (s *Shell) Run() error {
	rl, err := readline.NewEx(&readline.Config{
		Prompt:          "\033[1m\033[36mbrainers>\033[0m ",
		HistoryFile:     "/tmp/brainers_history.tmp",
		InterruptPrompt: "^C",
		EOFPrompt:       "exit",
		Stdout:          s.stdout,
		Stderr:          s.stderr,
	})
	if err != nil {
		return err
	}
	defer rl.Close()

	fmt.Fprintln(s.stdout, "BrainersOS Interactive Developer Shell")
	fmt.Fprintln(s.stdout, "Type 'help' for instructions, 'exit' or Ctrl-D to close.")
	fmt.Fprintln(s.stdout)

	for {
		line, errReadLine := rl.Readline()
		if errReadLine != nil { // Ctrl-D, Ctrl-C, EOF
			break
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if line == "exit" || line == "quit" {
			break
		}

		// Split line into arguments respecting spaces/quotes (simplistic split)
		args := parseLine(line)
		if len(args) == 0 {
			continue
		}

		// Prepare command execution
		s.rootCmd.SetArgs(args)
		if errExec := s.rootCmd.Execute(); errExec != nil {
			fmt.Fprintf(s.stderr, "Error executing command: %s\n", errExec.Error())
		}
		fmt.Fprintln(s.stdout)
	}

	fmt.Fprintln(s.stdout, "Goodbye!")
	return nil
}

func parseLine(line string) []string {
	var args []string
	var current []rune
	inQuotes := false
	quoteChar := rune(0)

	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '"' || r == '\'' {
			if inQuotes {
				if r == quoteChar {
					inQuotes = false
					args = append(args, string(current))
					current = nil
				} else {
					current = append(current, r)
				}
			} else {
				inQuotes = true
				quoteChar = r
			}
		} else if r == ' ' && !inQuotes {
			if len(current) > 0 {
				args = append(args, string(current))
				current = nil
			}
		} else {
			current = append(current, r)
		}
	}
	if len(current) > 0 {
		args = append(args, string(current))
	}
	return args
}
