package cobrahelptree

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestHumanHelpFitsGeneratedCommands(t *testing.T) {
	for _, width := range []int{20, 60, 80} {
		root := &cobra.Command{Use: "application-with-a-long-name [a-very-long-argument]", Long: strings.Repeat("Long description 界 ", 20), Example: strings.Repeat("example ", 20)}
		root.Flags().String("long-option", strings.Repeat("value", 20), "A long flag default")
		root.AddCommand(&cobra.Command{Use: "child", Run: func(*cobra.Command, []string) {}})
		root.InitDefaultCompletionCmd()
		var visit func(*cobra.Command)
		visit = func(c *cobra.Command) {
			assertWidthOrSingleWord(t, RenderTreeHelp(c, nil, TreeOptions{TerminalWidth: width}), width)
			for _, sub := range c.Commands() {
				visit(sub)
			}
		}
		visit(root)
	}
}
