package cobrahelptree

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/spf13/cobra"
)

// lineWith returns the first line of screen containing text.
func lineWith(t *testing.T, screen, text string) string {
	t.Helper()
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, text) {
			return line
		}
	}
	t.Fatalf("no line contains %q in:\n%s", text, screen)
	return ""
}

// assertWidthOrSingleWord fails on any line wider than width, unless the line is
// one unbreakable word, which the library leaves whole for the terminal to fold.
func assertWidthOrSingleWord(t *testing.T, screen string, width int) {
	t.Helper()
	for _, line := range strings.Split(screen, "\n") {
		if strings.HasSuffix(line, " ") {
			t.Errorf("trailing whitespace: %q", line)
		}
		if got := runewidth.StringWidth(line); got > width && len(strings.Fields(strings.Trim(line, " │├╰─#"))) > 1 {
			t.Errorf("line uses %d cells at width %d: %q", got, width, line)
		}
	}
}

// assertWrappedWhole fails unless screen fits width and still holds every word of
// text in order.
func assertWrappedWhole(t *testing.T, screen string, width int, text string) {
	t.Helper()
	assertWidthOrSingleWord(t, screen, width)
	flattened := strings.Join(strings.Fields(strings.ReplaceAll(screen, "# ", "")), " ")
	if !strings.Contains(flattened, strings.Join(strings.Fields(text), " ")) {
		t.Errorf("text was not kept whole: %q in:\n%s", text, screen)
	}
}

func TestHumanScreensKeepEveryWordAtEveryWidth(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("Long description 界 ", 20))
	for _, width := range []int{1, 2, 20, 40, 60, 80, 100} {
		root := buildSampleCommandHierarchy()
		root.Long = long
		root.Example = strings.Repeat("example ", 30)
		root.Deprecated = strings.Repeat("deprecation ", 20)
		root.AddCommand(leafCommand(strings.Repeat("long-command", 10), "Long label"))
		root.Flags().String("flag-with-text", "", strings.Repeat("flag words ", 20))
		opt := TreeOptions{TerminalWidth: width}
		catalog := TechCatalog{"app": {
			Args:       []ArgSpec{{Name: "<a>", Description: strings.Repeat("arg words ", 20)}},
			Env:        []EnvSpec{{Name: "APP_A", Description: strings.Repeat("env words ", 20)}},
			Quickstart: []QuickstartItem{{Command: "app run", Comment: strings.Repeat("quick words ", 20)}},
		}}

		help := RenderTreeHelp(root, catalog, opt)
		assertWrappedWhole(t, help, width, long)
		for _, text := range []string{root.Example, root.Deprecated, catalog["app"].Args[0].Description, catalog["app"].Env[0].Description, catalog["app"].Quickstart[0].Comment, "flag words flag words"} {
			assertWrappedWhole(t, help, width, text)
		}
		assertWidthOrSingleWord(t, RenderTreeUsage(root, nil, opt), width)
		assertWidthOrSingleWord(t, FormatCommandTree(root, opt), width)
	}
}

func TestWrappedDescriptionsKeepTheirColumnAndRails(t *testing.T) {
	root := &cobra.Command{Use: "app"}
	group := &cobra.Command{Use: "group", Short: "Group"}
	group.AddCommand(leafCommand("first", strings.Repeat("alpha ", 20)))
	group.AddCommand(leafCommand("second", "Short"))
	root.AddCommand(group, leafCommand("wide-界", strings.Repeat("beta ", 20)))

	lines := strings.Split(FormatCommandTree(root, TreeOptions{TerminalWidth: 60}), "\n")
	var conts []string
	for _, line := range lines {
		if strings.HasSuffix(line, "alpha") && !strings.Contains(line, "first") {
			conts = append(conts, line)
		}
	}
	if len(conts) == 0 {
		t.Fatalf("description did not wrap:\n%s", strings.Join(lines, "\n"))
	}
	col := runewidth.StringWidth(strings.Split(lineWith(t, strings.Join(lines, "\n"), "first"), "alpha")[0])
	for _, line := range conts {
		if !strings.HasPrefix(line, "│  │") {
			t.Errorf("continuation broke the rails: %q", line)
		}
		if got := runewidth.StringWidth(strings.Split(line, "alpha")[0]); got != col {
			t.Errorf("continuation starts at %d, want %d: %q", got, col, line)
		}
	}
}

func TestNarrowColumnsStackDescriptionsUnderTheirLabel(t *testing.T) {
	root := &cobra.Command{Use: "app", Run: func(*cobra.Command, []string) {}}
	root.Flags().String("a-rather-long-flag-name", "", "Describes the flag in several words")

	out := RenderTreeHelp(root, nil, TreeOptions{TerminalWidth: 40})
	label := lineWith(t, out, "--a-rather-long-flag-name")
	if strings.TrimSpace(label) != "--a-rather-long-flag-name string" {
		t.Errorf("label shares a line with its description: %q", label)
	}
	if line := lineWith(t, out, "Describes"); !strings.HasPrefix(line, flagRail+stackedDescIndent) {
		t.Errorf("description is not stacked under its flag: %q", line)
	}
	assertWrappedWhole(t, out, 40, "Describes the flag in several words")
}

func TestRowsWithoutDescriptionsHaveNoTrailingSpace(t *testing.T) {
	root := &cobra.Command{Use: "app", Run: func(*cobra.Command, []string) {}}
	root.Flags().String("bare", "", "")
	for _, width := range []int{0, 80} {
		t.Setenv("COLUMNS", "")
		withNonTerminalStdout(t)
		assertWidthOrSingleWord(t, RenderTreeHelp(root, nil, TreeOptions{TerminalWidth: width}), 1000)
	}
}

func TestMultiLineFlagUsageKeepsItsLines(t *testing.T) {
	root := &cobra.Command{Use: "app", Run: func(*cobra.Command, []string) {}}
	root.Flags().String("mode", "", "first line\nsecond line")
	t.Setenv("COLUMNS", "")
	withNonTerminalStdout(t)

	out := RenderTreeHelp(root, nil, TreeOptions{})
	first, second := lineWith(t, out, "first line"), lineWith(t, out, "second line")
	if got, want := strings.Index(second, "second"), strings.Index(first, "first"); got != want {
		t.Errorf("second line starts at %d, want %d:\n%s", got, want, out)
	}
}

func TestWrapProse(t *testing.T) {
	for _, tt := range []struct {
		name  string
		text  string
		width int
		want  string
	}{
		{"unknown width", "\tkeeps   everything ", 0, "\tkeeps   everything "},
		{"indented continuation", "    one two three", 12, "    one two\n    three"},
		{"aligned spaces survive", "a   b   c", 20, "a   b   c"},
		{"wide word stays whole", "tiny enormousword tiny", 8, "tiny\nenormousword\ntiny"},
		{"wide characters count two cells", "界界 界界 界界", 10, "界界 界界\n界界"},
		{"paragraphs stay apart", "one\n\ntwo", 10, "one\n\ntwo"},
		{"trailing spaces go", "one   ", 10, "one"},
		{"tab stops", "a\tb\n界\tc", 20, "a       b\n界      c"},
		{"multiple stops", "a\tb\tc", 20, "a       b       c"},
		{"aligned stop", "12345678\tx", 20, "12345678        x"},
		{"leading tabs", "\t\tx", 20, "                x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrapProse(tt.text, tt.width); got != tt.want {
				t.Errorf("wrapProse(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
			}
		})
	}
}

func TestHumanScreensLeaveUnknownWidthUnwrapped(t *testing.T) {
	withNonTerminalStdout(t)
	t.Setenv("COLUMNS", "")
	text := strings.TrimSpace(strings.Repeat("description ", 30))
	root := &cobra.Command{Use: "app", Long: text, Example: text}
	root.AddCommand(leafCommand("child", text))
	for _, screen := range []string{RenderTreeHelp(root, nil, TreeOptions{}), RenderTreeUsage(root, nil, TreeOptions{}), FormatCommandTree(root, TreeOptions{})} {
		if !strings.Contains(screen, text) {
			t.Fatalf("unknown width wrapped content: %q", screen)
		}
	}
}
