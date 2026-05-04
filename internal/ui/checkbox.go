package ui

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	cterm "github.com/charmbracelet/x/term"
)

// CheckboxItem is a single entry in a MultiSelect prompt.
type CheckboxItem struct {
	Label    string
	Detail   string // secondary info displayed on the right (confidence, status)
	Selected bool
	Disabled bool // shown but not toggleable (e.g. unsupported agents)
}

var (
	styleCheckChecked  = lipgloss.NewStyle().Foreground(ColorSuccess).Bold(true)
	styleCheckCursor   = lipgloss.NewStyle().Foreground(ColorPrimary).Bold(true)
	styleCheckDisabled = lipgloss.NewStyle().Foreground(ColorMuted)
	styleCheckLabelFoc = lipgloss.NewStyle().Bold(true)
	styleCheckDetail   = lipgloss.NewStyle().Foreground(ColorMuted)
	styleCheckFooter   = lipgloss.NewStyle().Foreground(ColorMuted).Italic(true)
)

// MultiSelect renders an interactive checkbox list.
//   - ↑↓ moves the cursor
//   - Space toggles the focused item
//   - Enter confirms
//
// Returns a copy of items with their final Selected states.
// Falls back to a numbered text prompt when stdin is not a TTY.
func MultiSelect(title string, items []CheckboxItem) ([]CheckboxItem, error) {
	if cterm.IsTerminal(os.Stdin.Fd()) {
		return multiSelectInteractive(title, items)
	}
	return multiSelectFallback(title, items)
}

func multiSelectInteractive(title string, items []CheckboxItem) ([]CheckboxItem, error) {
	oldState, err := cterm.MakeRaw(os.Stdin.Fd())
	if err != nil {
		// Can't enter raw mode — degrade gracefully.
		return multiSelectFallback(title, items)
	}
	defer func() { _ = cterm.Restore(os.Stdin.Fd(), oldState) }()

	result := make([]CheckboxItem, len(items))
	copy(result, items)

	// Position cursor on the first non-disabled item.
	cursor := firstEnabled(result, 0)

	out := os.Stdout
	firstRender := true

	// fixedLines = title(1) + title-margin(1) + hint(1) + blank(1) + footer(1) = 5
	// StyleHeader has MarginBottom(1), which appends an extra \n to its rendered
	// output, making the title occupy 2 terminal rows.
	const fixedLines = 5

	render := func() {
		if !firstRender {
			// Move cursor up to the top of the block and redraw.
			_, _ = fmt.Fprintf(out, "\033[%dA", len(result)+fixedLines)
		}
		firstRender = false

		var sb strings.Builder

		// Title
		sb.WriteString("\r")
		sb.WriteString(StyleHeader.Render(title))
		sb.WriteString("\033[K\r\n")

		// Hint row
		sb.WriteString("\r")
		sb.WriteString(styleCheckFooter.Render("  ↑↓ navigate · Space toggle · Enter confirm"))
		sb.WriteString("\033[K\r\n")

		// Blank separator
		sb.WriteString("\r\033[K\r\n")

		// Items
		for i, item := range result {
			sb.WriteString("\r")

			// Cursor indicator
			if i == cursor {
				sb.WriteString(styleCheckCursor.Render("▶ "))
			} else {
				sb.WriteString("  ")
			}

			// Checkbox glyph
			switch {
			case item.Disabled:
				sb.WriteString(styleCheckDisabled.Render("[ ] "))
			case item.Selected:
				sb.WriteString(styleCheckChecked.Render("[✓] "))
			default:
				sb.WriteString("[ ] ")
			}

			// Label
			if item.Disabled {
				sb.WriteString(styleCheckDisabled.Render(item.Label))
			} else if i == cursor {
				sb.WriteString(styleCheckLabelFoc.Render(item.Label))
			} else {
				sb.WriteString(item.Label)
			}

			// Detail
			if item.Detail != "" {
				sb.WriteString("   ")
				sb.WriteString(styleCheckDetail.Render(item.Detail))
			}

			sb.WriteString("\033[K\r\n")
		}

		// Footer: selected count
		n := countSelected(result)
		total := len(result) - countDisabled(result)
		sb.WriteString("\r")
		sb.WriteString(styleCheckFooter.Render(fmt.Sprintf("  %d of %d selected", n, total)))
		sb.WriteString("\033[K\r\n")

		_, _ = fmt.Fprint(out, sb.String())
	}

	render()

	buf := make([]byte, 4)
	for {
		n, readErr := os.Stdin.Read(buf)
		if readErr != nil || n == 0 {
			break
		}

		switch {
		case n == 1 && buf[0] == 13: // Enter
			_, _ = fmt.Fprint(out, "\r\n")
			return result, nil

		case n == 1 && buf[0] == 32: // Space
			if !result[cursor].Disabled {
				result[cursor].Selected = !result[cursor].Selected
			}

		case n == 1 && (buf[0] == 3 || buf[0] == 4): // Ctrl+C / Ctrl+D
			_ = cterm.Restore(os.Stdin.Fd(), oldState)
			_, _ = fmt.Fprint(out, "\r\nAborted.\r\n")
			os.Exit(0)

		case n == 3 && buf[0] == 27 && buf[1] == 91: // ESC [ A/B
			switch buf[2] {
			case 65: // Up arrow
				cursor = prevEnabled(result, cursor)
			case 66: // Down arrow
				cursor = nextEnabled(result, cursor)
			}
		}

		render()
	}

	return result, nil
}

// multiSelectFallback renders a numbered list and accepts space-separated
// toggle indices from stdin — used when stdout is not an interactive terminal.
func multiSelectFallback(title string, items []CheckboxItem) ([]CheckboxItem, error) {
	result := make([]CheckboxItem, len(items))
	copy(result, items)

	fmt.Println(StyleHeader.Render(title))
	fmt.Println()

	for i, item := range result {
		glyph := "[ ]"
		if item.Disabled {
			glyph = styleCheckDisabled.Render("[—]")
		} else if item.Selected {
			glyph = styleCheckChecked.Render("[✓]")
		}
		detail := ""
		if item.Detail != "" {
			detail = "   " + styleCheckDetail.Render(item.Detail)
		}
		fmt.Printf("  %d) %s %s%s\n", i+1, glyph, item.Label, detail)
	}

	total := len(result) - countDisabled(result)
	fmt.Printf("\n  %d of %d pre-selected.\n", countSelected(result), total)
	fmt.Println("  Enter numbers to toggle (e.g. \"1 2\"), or press Enter to confirm defaults:")
	fmt.Print("  > ")

	scanner := bufio.NewScanner(os.Stdin)
	if scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			for _, part := range strings.Fields(line) {
				idx, err := strconv.Atoi(part)
				if err != nil || idx < 1 || idx > len(result) {
					continue
				}
				if !result[idx-1].Disabled {
					result[idx-1].Selected = !result[idx-1].Selected
				}
			}
		}
	}

	return result, nil
}

func firstEnabled(items []CheckboxItem, from int) int {
	for i := from; i < len(items); i++ {
		if !items[i].Disabled {
			return i
		}
	}
	return from
}

func nextEnabled(items []CheckboxItem, current int) int {
	for i := current + 1; i < len(items); i++ {
		if !items[i].Disabled {
			return i
		}
	}
	return current
}

func prevEnabled(items []CheckboxItem, current int) int {
	for i := current - 1; i >= 0; i-- {
		if !items[i].Disabled {
			return i
		}
	}
	return current
}

func countSelected(items []CheckboxItem) int {
	n := 0
	for _, item := range items {
		if item.Selected && !item.Disabled {
			n++
		}
	}
	return n
}

func countDisabled(items []CheckboxItem) int {
	n := 0
	for _, item := range items {
		if item.Disabled {
			n++
		}
	}
	return n
}
