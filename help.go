package cobrahelptree

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
	"github.com/spf13/cobra"
)

// RenderTreeHelp builds the screen cobra prints for --help: the command's long
// description followed by its usage screen. It mutates cmd: see the package
// Concurrency note.
//
// The split mirrors cobra's own. Its defaultHelpFunc prints the description and
// then delegates to UsageString, so replacing only one of the two leaves the
// other rendering cobra's flat command list.
func RenderTreeHelp(cmd *cobra.Command, cat TechCatalog, opt TreeOptions) string {
	if cmd == nil {
		return ""
	}
	opt.TerminalWidth = effectiveTerminalWidth(opt)

	var sb strings.Builder

	if cmd.Long != "" {
		sb.WriteString(wrapProse(strings.TrimSpace(cmd.Long), opt.TerminalWidth))
		sb.WriteString("\n\n")
	} else if cmd.Short != "" {
		sb.WriteString(wrapProse(strings.TrimSpace(cmd.Short), opt.TerminalWidth))
		sb.WriteString("\n\n")
	}

	sb.WriteString(RenderTreeUsage(cmd, cat, opt))

	return trimTrailingSpace(sb.String())
}

// RenderTreeUsage builds the screen cobra prints after a flag or argument error:
// everything RenderTreeHelp prints except the long description, with the command
// tree under "Available Commands:". It mutates cmd: see the package Concurrency
// note.
func RenderTreeUsage(cmd *cobra.Command, cat TechCatalog, opt TreeOptions) string {
	if cmd == nil {
		return ""
	}

	// Detected once and pinned, so every block of the screen wraps to the same width
	// even if the terminal is resized mid-render.
	opt = opt.resolve()
	opt.TerminalWidth = effectiveTerminalWidth(opt)

	// Read the flag sets before UseLine. Reading them merges cobra's persistent
	// flag sets, which flips HasAvailableFlags and so decides whether UseLine
	// appends "[flags]"; collecting them afterwards makes a command's first render
	// differ from every later one.
	localFlags := flagRows(cmd.LocalFlags())
	inheritedFlags := flagRows(cmd.InheritedFlags())

	var sb strings.Builder

	// Cobra keeps a deprecated command out of its parent's listing and prints the
	// Deprecated string only once the command runs, so its own help screen is the
	// only place a user who still has it scripted can be warned before running it.
	// The wording is the caller's, exactly as cobra prints it at run time.
	if cmd.Deprecated != "" {
		sb.WriteString(wrapProse(fmt.Sprintf("Deprecated: %s", strings.TrimSpace(cmd.Deprecated)), opt.TerminalWidth))
		sb.WriteString("\n\n")
	}

	sb.WriteString("Usage:\n")
	sb.WriteString(wrapProse("  "+usageLine(cmd, opt.HideGeneratedCommands), opt.TerminalWidth))
	sb.WriteString("\n")

	// The arguments block, the command tree, and the environment variables block
	// are one screen, so they are measured together and share a description column.
	// Cobra carries no per-argument or per-env description of its own, so the
	// catalog is the only source for both.
	info := cat[cmd.CommandPath()]
	args := argRows(info.Args)
	tree := commandTreeRows(cmd, opt)
	envs := envRows(info.Env)
	descStartCol := descStartColumn(opt, args, tree, envs)

	if len(args) > 0 {
		writeHeading(&sb, "Arguments:", opt.TerminalWidth)
		sb.WriteString(renderLabelRows(args, descStartCol, opt, opt.TerminalWidth))
	}

	treeStr := renderLabelRows(tree, descStartCol, opt, opt.TerminalWidth)
	if treeStr != "" {
		writeHeading(&sb, "Available Commands:", opt.TerminalWidth)
		sb.WriteString(treeStr)
	}

	if len(envs) > 0 {
		writeHeading(&sb, "Environment Variables:", opt.TerminalWidth)
		sb.WriteString(renderLabelRows(envs, descStartCol, opt, opt.TerminalWidth))
	}

	// Flags local to this command, then those inherited from its parents.
	if len(localFlags) > 0 {
		writeHeading(&sb, "Flags:", opt.TerminalWidth)
		sb.WriteString(renderFlagRows(localFlags, opt.TerminalWidth))
	}
	if len(inheritedFlags) > 0 {
		writeHeading(&sb, "Global Flags:", opt.TerminalWidth)
		sb.WriteString(renderFlagRows(inheritedFlags, opt.TerminalWidth))
	}

	quickstartStr := renderQuickstart(info.Quickstart, opt, opt.TerminalWidth)
	if quickstartStr != "" {
		writeHeading(&sb, "Quickstart:", opt.TerminalWidth)
		sb.WriteString(quickstartStr)
	}

	if cmd.Example != "" {
		writeHeading(&sb, "Examples:", opt.TerminalWidth)
		sb.WriteString(wrapProse(strings.TrimRight(cmd.Example, "\n"), opt.TerminalWidth))
		sb.WriteString("\n")
	}

	if treeStr != "" {
		hint := fmt.Sprintf("Use %q for more information about a command.", cmd.CommandPath()+" [command] --help")
		sb.WriteString("\n")
		sb.WriteString(wrapProse(hint, opt.TerminalWidth))
		sb.WriteString("\n")
	}

	return trimTrailingSpace(sb.String())
}

// writeHeading writes a section heading after the blank line that separates it
// from the section above.
func writeHeading(sb *strings.Builder, heading string, termWidth int) {
	sb.WriteString("\n")
	sb.WriteString(wrapProse(heading, termWidth))
	sb.WriteString("\n")
}

// usageLine returns cobra's usage line for cmd, with " [command]" appended when
// cmd has subcommands to list and the line does not say so already. Cobra's own
// template prints that as a second usage line; both modes here state it on the
// one line, so the human screen and the agent screen describe the same syntax.
//
// Call it after the command's flags have been read: reading them decides whether
// cobra appends "[flags]". See applicableFlags.
func usageLine(cmd *cobra.Command, hideGenerated bool) string {
	line := cmd.UseLine()
	if len(visibleSubcommands(cmd, hideGenerated)) > 0 && !strings.Contains(line, "[command]") {
		line += " [command]"
	}
	return line
}

const (
	quickstartIndent = "  "
	quickstartMarker = "# "
)

// renderQuickstart renders quickstart items with commands indented and inline
// comments aligned to a shared column and prefixed with "# ".
func renderQuickstart(items []QuickstartItem, opt TreeOptions, termWidth int) string {
	rows := make([]labelRow, 0, len(items))
	widest := 0
	for _, item := range items {
		label := quickstartIndent + item.Command
		widest = max(widest, runewidth.StringWidth(label))
		rows = append(rows, labelRow{label: label, desc: cleanQuickstartComment(item.Comment), marker: quickstartMarker})
	}
	return renderLabelRows(rows, widest+opt.MinPadding, opt, termWidth)
}
