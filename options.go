package cobrahelptree

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Fallbacks applied to any TreeOptions field left at its zero value, which is
// what makes the zero value of TreeOptions a fully configured value.
const (
	defaultMinPadding    = 2
	defaultMinLabelWidth = 20
)

// TreeOptions configures how the command tree is formatted. Every field applies
// to human-mode rendering only, so it is what the tree renderers accept.
type TreeOptions struct {
	IncludeRoot   bool // If true, renders the root command node at top
	MinPadding    int  // Minimum padding between a label and its description (0 = 2)
	MinLabelWidth int  // Minimum cells reserved for the command and argument columns before padding (0 = 20)
	TerminalWidth int  // Width human help wraps to, never cutting text (0 = auto-detect; unknown leaves lines unwrapped)

	// HideGeneratedCommands drops the commands the CLI did not define itself from
	// the human help screens: the completion command cobra generates, with its
	// per-shell subtree, and the skill command HelpOptions.Skill adds. Both still
	// run when invoked.
	//
	// The zero value keeps them, which for completion is what cobra's own help
	// does. Set this when the tree should show only the commands the CLI itself
	// defines: the completion command arrives with four shell children, so it
	// costs five lines above the CLI's first real command in a format whose purpose
	// is a readable hierarchy, and the skill command is one a person has no use for.
	//
	// It is human-mode formatting, so it does not apply to agent mode, where the
	// contract is a full description of the interface the binary accepts.
	HideGeneratedCommands bool
}

// Validate reports the first invalid field, if any. Zero means "use the default"
// for every sizing field, so a negative value is a caller mistake rather than a
// request for the default and is reported instead of being silently coerced.
func (o TreeOptions) Validate() error {
	for _, f := range []struct {
		name  string
		value int
	}{
		{"MinPadding", o.MinPadding},
		{"MinLabelWidth", o.MinLabelWidth},
		{"TerminalWidth", o.TerminalWidth},
	} {
		if f.value < 0 {
			return fmt.Errorf("cobrahelptree: %s must be zero (use the default) or positive, got %d", f.name, f.value)
		}
	}
	return nil
}

// resolve returns a copy with every unset sizing field replaced by its fallback,
// so callers can pass a partially populated TreeOptions without losing defaults.
func (o TreeOptions) resolve() TreeOptions {
	if o.MinPadding <= 0 {
		o.MinPadding = defaultMinPadding
	}
	if o.MinLabelWidth <= 0 {
		o.MinLabelWidth = defaultMinLabelWidth
	}
	return o
}

// HelpOptions configures a help screen across both modes. It exists solely where
// the composition is real: Setup.
type HelpOptions struct {
	Catalog      TechCatalog // Optional per-command metadata, read by both modes
	Tree         TreeOptions // Human-mode tree formatting
	DisableAgent bool        // If true, always renders the human tree, ignoring AGENT

	// OnHelpWriteError receives the error when a help screen cannot be written.
	// Cobra's help func has no error return, so without this a failed --help exits
	// zero. Setting it lets a CLI record the failure and exit nonzero, and the
	// library then writes nothing to stderr itself, leaving the report to the CLI.
	//
	// The zero value prints the error to the command's stderr. Usage screens are
	// unaffected: their write errors are returned through cobra.
	OnHelpWriteError func(cmd *cobra.Command, err error)

	// Skill names the GitHub repository that publishes the CLI's skill for AI
	// agents. When it is set, Setup adds a "skill" command to the root that prints
	// how to install the skill with the Skills CLI and where it is published, and
	// every AGENT=1 screen opens with an alert telling the agent to read it first.
	// The skill itself stays in the repository rather than in the binary.
	//
	// The zero value adds neither. It is content rather than formatting, like
	// Catalog, so it sits here rather than in either mode's options.
	Skill SkillSource
}

// Validate reports the first invalid field, if any.
func (o HelpOptions) Validate() error {
	if err := o.Tree.Validate(); err != nil {
		return err
	}
	return o.Skill.Validate()
}
