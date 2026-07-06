package renderer

import (
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	ColorReset  = "\033[0m"
	ColorRed    = "\033[31m"
	ColorGreen  = "\033[32m"
	ColorYellow = "\033[33m"
	ColorBlue   = "\033[34m"
	ColorPurple = "\033[35m"
	ColorCyan   = "\033[36m"
	ColorGray   = "\033[37m"
	ColorBold   = "\033[1m"
)

type TerminalRenderer struct {
	out io.Writer
}

func NewTerminalRenderer(out io.Writer) *TerminalRenderer {
	return &TerminalRenderer{out: out}
}

func (tr *TerminalRenderer) Success(msg string) {
	fmt.Fprintf(tr.out, "%s%s✓ %s%s\n", ColorBold, ColorGreen, msg, ColorReset)
}

func (tr *TerminalRenderer) Error(msg string) {
	fmt.Fprintf(tr.out, "%s%s✗ %s%s\n", ColorBold, ColorRed, msg, ColorReset)
}

func (tr *TerminalRenderer) Warning(msg string) {
	fmt.Fprintf(tr.out, "%s%s⚠ %s%s\n", ColorBold, ColorYellow, msg, ColorReset)
}

func (tr *TerminalRenderer) Info(msg string) {
	fmt.Fprintf(tr.out, "%s%sℹ %s%s\n", ColorBold, ColorBlue, msg, ColorReset)
}

func (tr *TerminalRenderer) Heading(msg string) {
	fmt.Fprintf(tr.out, "\n%s%s=== %s ===%s\n", ColorBold, ColorCyan, msg, ColorReset)
}

func (tr *TerminalRenderer) StartSpinner(msg string, done chan bool) {
	spinner := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	go func() {
		i := 0
		for {
			select {
			case <-done:
				// Clear line
				fmt.Fprintf(tr.out, "\r\033[K")
				return
			default:
				fmt.Fprintf(tr.out, "\r%s%s %s%s", ColorCyan, spinner[i], msg, ColorReset)
				i = (i + 1) % len(spinner)
				time.Sleep(100 * time.Millisecond)
			}
		}
	}()
}

func (tr *TerminalRenderer) RenderTree(title string, nodes []string, leaves map[string][]string) {
	fmt.Fprintf(tr.out, "%s%s%s%s\n", ColorBold, ColorBlue, title, ColorReset)
	for i, node := range nodes {
		isLastNode := i == len(nodes)-1
		nodePrefix := "├── "
		leafPrefix := "│   "
		if isLastNode {
			nodePrefix = "└── "
			leafPrefix = "    "
		}
		fmt.Fprintf(tr.out, "%s%s%s\n", nodePrefix, ColorBold, node)
		
		subNodes, hasSub := leaves[node]
		if hasSub {
			for j, sub := range subNodes {
				isLastSub := j == len(subNodes)-1
				subPrefix := "├── "
				if isLastSub {
					subPrefix = "└── "
				}
				fmt.Fprintf(tr.out, "%s%s%s%s\n", leafPrefix, subPrefix, ColorGray, sub)
			}
		}
	}
	fmt.Fprint(tr.out, ColorReset)
}

func (tr *TerminalRenderer) RenderProgressBar(msg string, percent int) {
	width := 40
	completed := (percent * width) / 100
	if completed > width {
		completed = width
	}
	bar := strings.Repeat("█", completed) + strings.Repeat("░", width-completed)
	fmt.Fprintf(tr.out, "\r%s: [%s] %d%%", msg, bar, percent)
	if percent >= 100 {
		fmt.Fprintln(tr.out)
	}
}

func (tr *TerminalRenderer) RenderDiff(oldStr, newStr string) {
	oldLines := strings.Split(oldStr, "\n")
	newLines := strings.Split(newStr, "\n")

	// Simplified line-by-line diff for CLI visual display
	max := len(oldLines)
	if len(newLines) > max {
		max = len(newLines)
	}

	for i := 0; i < max; i++ {
		if i < len(oldLines) && i < len(newLines) {
			if oldLines[i] == newLines[i] {
				fmt.Fprintf(tr.out, "  %s\n", oldLines[i])
			} else {
				fmt.Fprintf(tr.out, "%s- %s%s\n", ColorRed, oldLines[i], ColorReset)
				fmt.Fprintf(tr.out, "%s+ %s%s\n", ColorGreen, newLines[i], ColorReset)
			}
		} else if i < len(oldLines) {
			fmt.Fprintf(tr.out, "%s- %s%s\n", ColorRed, oldLines[i], ColorReset)
		} else if i < len(newLines) {
			fmt.Fprintf(tr.out, "%s+ %s%s\n", ColorGreen, newLines[i], ColorReset)
		}
	}
}
