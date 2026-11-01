package cobrahelptree

import (
	"strings"

	"github.com/mattn/go-runewidth"
	"github.com/spf13/pflag"
)

const (
	// minDescriptionCells is the narrowest description column worth keeping. Below
	// it a description reads as a stack of single words, so it moves under its label.
	minDescriptionCells = 20
	// stackedDescIndent indents a description moved under its label.
	stackedDescIndent = "    "
	// labelHangIndent indents the continuation of a label wider than the terminal.
	labelHangIndent = "  "

	// flagPadding and flagRail match pflag's layout: three cells after the widest
	// flag, and a label that starts at most six cells in.
	flagPadding = 3
	flagRail    = "    "
)

// labelRow is one entry of a two-column block: a label such as a tree branch or
// an argument name, and the description that follows it.
type labelRow struct {
	label string
	desc  string
	// rail starts every continuation line, so a tree's branch lines stay unbroken
	// beside a description that wraps.
	rail string
	// marker opens every description line, so a wrapped quickstart comment stays a
	// comment on each line.
	marker string
}

// descStartColumn returns the column at which every description on one screen
// begins: the widest label across all of the screen's blocks, floored at
// MinLabelWidth, plus the padding. Passing every block's rows in one call is what
// lines the arguments block up with the command tree below it.
//
// It measures terminal cell width rather than rune count: a CJK ideograph or
// emoji is one rune in two columns, so counting runes shifts the column.
func descStartColumn(opt TreeOptions, rowSets ...[]labelRow) int {
	widest := opt.MinLabelWidth
	for _, rows := range rowSets {
		for _, r := range rows {
			if w := runewidth.StringWidth(r.label); w > widest {
				widest = w
			}
		}
	}
	return widest + opt.MinPadding
}

// renderLabelRows renders rows as a two-column block whose descriptions start at
// descStartCol. It is the single alignment rule shared by every block of a screen.
//
// opt must already be resolved. A termWidth of zero or less disables wrapping,
// which is what a non-terminal stdout reports.
func renderLabelRows(rows []labelRow, descStartCol int, opt TreeOptions, termWidth int) string {
	var sb strings.Builder
	for _, r := range rows {
		sb.WriteString(r.render(descStartCol, opt.MinPadding, termWidth))
	}
	return sb.String()
}

// render lays out one row. The description stays in its column while the column
// is wide enough to read, and otherwise moves under the label. A label that wraps
// also moves it, since no single line then ends where the column starts.
func (r labelRow) render(descStartCol, padding, termWidth int) string {
	indent, body := splitIndent(r.label)
	labelLines := wrapWords(indent, body, r.rail+labelHangIndent, termWidth)
	if r.desc == "" {
		return joinLines(labelLines)
	}

	isStacked := termWidth > 0 && (termWidth-descStartCol < minDescriptionCells || len(labelLines) > 1)
	if isStacked {
		prefix := r.rail + stackedDescIndent + r.marker
		return joinLines(labelLines) + joinLines(r.wrapDesc(prefix, prefix, termWidth))
	}

	label := labelLines[len(labelLines)-1]
	padLen := max(descStartCol-runewidth.StringWidth(label), padding)
	railPad := max(descStartCol-runewidth.StringWidth(r.rail), 0)
	first := label + strings.Repeat(" ", padLen) + r.marker
	cont := r.rail + strings.Repeat(" ", railPad) + r.marker
	return joinLines(r.wrapDesc(first, cont, termWidth))
}

// wrapDesc wraps the description line by line, keeping the line breaks its author
// wrote. Only the first line of the first paragraph starts with first.
func (r labelRow) wrapDesc(first, cont string, termWidth int) []string {
	var lines []string
	start := first
	for _, line := range strings.Split(r.desc, "\n") {
		if termWidth > 0 {
			line = expandTabs(line)
		}
		lines = append(lines, wrapWords(start, line, cont, termWidth)...)
		start = cont
	}
	return lines
}

// joinLines ends each line with a newline. Trimming here keeps a line that holds
// only a rail or padding from ending in spaces.
func joinLines(lines []string) string {
	var sb strings.Builder
	for _, line := range lines {
		sb.WriteString(strings.TrimRight(line, " "))
		sb.WriteString("\n")
	}
	return sb.String()
}

// flagRows turns a flag set into rows of a two-column block. Each flag's text is
// pflag's own, read from a one-flag set, because its name, type and default
// formatting live in unexported functions that a copy here would drift from.
func flagRows(flags *pflag.FlagSet) []labelRow {
	var rows []labelRow
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		probe := *f
		single := pflag.NewFlagSet("", pflag.ContinueOnError)
		single.AddFlag(&probe)

		indent, body := splitIndent(strings.TrimRight(single.FlagUsagesWrapped(0), "\n"))
		label, desc, _ := strings.Cut(body, "  ")
		rows = append(rows, labelRow{label: indent + label, desc: dedentLines(desc), rail: flagRail})
	})
	return rows
}

// renderFlagRows renders one flag block. Each block sets its own column, as
// pflag's does, because flag labels are much wider than the screen's other labels.
func renderFlagRows(rows []labelRow, termWidth int) string {
	opt := TreeOptions{MinPadding: flagPadding}
	return renderLabelRows(rows, descStartColumn(opt, rows), opt, termWidth)
}

// dedentLines strips the column padding pflag puts on a multi-line usage string.
func dedentLines(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, "\n")
}
