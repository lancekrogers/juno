package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/lancekrogers/juno/internal/tidy"
)

// Everything the program shows goes through this file. Text that is also
// spoken is built elsewhere and arrives here as plain words: styling is added
// only on the way to the screen, and lipgloss drops it when the output is not
// a terminal or NO_COLOR is set.
var (
	accent = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#A78BFA"}
	green  = lipgloss.AdaptiveColor{Light: "#047857", Dark: "#34D399"}
	amber  = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"}
	muted  = lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#8B8FA3"}

	brandStyle  = lipgloss.NewStyle().Bold(true).Foreground(accent)
	junoStyle   = lipgloss.NewStyle().Bold(true).Foreground(accent)
	youStyle    = lipgloss.NewStyle().Bold(true).Foreground(green)
	folderStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	newStyle    = lipgloss.NewStyle().Bold(true)
	dim         = lipgloss.NewStyle().Foreground(muted)
	warn        = lipgloss.NewStyle().Foreground(amber)
	good        = lipgloss.NewStyle().Foreground(green)

	// The progress and status lines are redrawn in place on stderr, so they
	// are only drawn when stderr is a terminal.
	live       = term.IsTerminal(os.Stderr.Fd())
	statusOpen bool
)

func width() int {
	w, _, err := term.GetSize(os.Stdout.Fd())
	if err != nil || w <= 0 {
		return 96
	}
	return min(max(w, 60), 110)
}

// status shows a line that the next thing printed will replace.
func status(text string) {
	if !live {
		return
	}
	fmt.Fprint(os.Stderr, "\r\033[K  "+text)
	statusOpen = true
}

func clearStatus() {
	if statusOpen {
		fmt.Fprint(os.Stderr, "\r\033[K")
		statusOpen = false
	}
}

func line(text string) {
	clearStatus()
	fmt.Println(text)
}

// home shortens a path for the banner: "~/Downloads" stays whole, and a
// folder deeper down shows only its last two parts.
func home(path string) string {
	if h, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, h+string(filepath.Separator)) {
		path = "~" + path[len(h):]
	}
	if parts := strings.Split(path, string(filepath.Separator)); len(parts) > 4 {
		return "…/" + strings.Join(parts[len(parts)-2:], "/")
	}
	return path
}

func banner(dir string) {
	title := brandStyle.Render("◆ juno")
	if dir != "" {
		title += dim.Render("  " + home(dir))
	}
	line("\n  " + title + "\n")
}

// progress draws "Looking ━━━━──── 12/35 name" in place.
func progress(done, total int, name string) {
	const cells = 24
	filled := cells * done / max(total, 1)
	bar := brandStyle.Render(strings.Repeat("━", filled)) + dim.Render(strings.Repeat("━", cells-filled))
	status(fmt.Sprintf("%s  %s  %s  %s", dim.Render("Looking"), bar, fmt.Sprintf("%d/%d", done, total),
		dim.Render(ansi.Truncate(name, max(width()-50, 10), "…"))))
}

// speech prints one side of the conversation with a hanging indent.
func speech(label lipgloss.Style, who, text string) {
	const gutter = 8
	body := lipgloss.NewStyle().Width(width() - gutter - 2).Render(text)
	who = label.Render(fmt.Sprintf("%-*s", gutter-2, who))
	line(lipgloss.JoinHorizontal(lipgloss.Top, "  "+who, body))
}

func junoSays(name, text string) { speech(junoStyle, name, text) }
func youSaid(text string)        { line(""); speech(youStyle, "You", text) }
func note(text string)           { line(dim.Render("  " + text)) }
func problem(text string)        { line(warn.Render("  " + text)) }
func success(text string)        { line(good.Render("  ✓ ") + text) }

// showPlan lists the plan grouped by the folder each file will end up in.
func showPlan(plan *tidy.Plan) {
	groups := map[string][]tidy.Move{}
	col := 12
	for _, m := range plan.Moves {
		folder := filepath.Dir(m.To)
		groups[folder] = append(groups[folder], m)
		col = max(col, lipgloss.Width(m.From))
	}
	col = min(col, (width()-10)*2/5)
	room := max(width()-col-10, 16)
	cell := func(s string) string {
		s = ansi.Truncate(s, col, "…")
		return s + strings.Repeat(" ", col-lipgloss.Width(s))
	}
	for _, folder := range tidy.Folders {
		moves := groups[folder]
		if len(moves) == 0 {
			continue
		}
		line("  " + folderStyle.Render(folder) + dim.Render(fmt.Sprintf("  %d", len(moves))))
		for _, m := range moves {
			to := filepath.Base(m.To)
			switch {
			case folder == tidy.Duplicates:
				line("    " + dim.Render(cell(m.From)) + dim.Render("  =  "+ansi.Truncate(m.About, room, "…")))
			case to == m.From:
				line("    " + dim.Render(cell(m.From)) + dim.Render("  →  "+ansi.Truncate("same name", room, "…")))
			default:
				line("    " + dim.Render(cell(m.From)) + dim.Render("  →  ") + newStyle.Render(ansi.Truncate(to, room, "…")))
			}
		}
		line("")
	}
	if len(plan.Left) > 0 {
		line("  " + lipgloss.NewStyle().Bold(true).Foreground(amber).Render("Left alone") + dim.Render(fmt.Sprintf("  %d", len(plan.Left))))
		for _, left := range plan.Left {
			line("    " + dim.Render(left))
		}
		line("")
	}
}

// stats is the plan in one quiet line. The spoken summary says the same
// thing in sentences.
func stats(plan *tidy.Plan) {
	parts := []string{count(len(plan.Moves)+len(plan.Left), "file"), fmt.Sprintf("%d renamed", plan.Renamed), count(len(plan.Counts), "folder")}
	if n := len(plan.Left); n > 0 {
		parts = append(parts, fmt.Sprintf("%d left alone", n))
	}
	note(strings.Join(append(parts, "nothing deleted"), "  ·  "))
	line("")
}

// confirm asks a yes/no question on the keyboard.
func confirm(question string) bool {
	clearStatus()
	fmt.Print("  " + newStyle.Render(question) + dim.Render(" [y/N] "))
	var answer string
	fmt.Scanln(&answer)
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
