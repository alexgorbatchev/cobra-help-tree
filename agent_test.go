package cobrahelptree

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestRenderAgentHelp(t *testing.T) {
	root := buildSampleCommandHierarchy()

	// 1. Nil check
	if got := RenderAgentHelp(nil, nil); got != "" {
		t.Errorf("expected empty string for nil command, got %q", got)
	}

	// 2. Default agent output
	agentOut := RenderAgentHelp(root, nil)
	if !strings.Contains(agentOut, "command: app") || !strings.Contains(agentOut, "summary: Sample CLI application") {
		t.Errorf("unexpected agent help output:\n%s", agentOut)
	}
	if !strings.Contains(agentOut, "subcommands:\n  - playlist: Inspect and manage playlists") {
		t.Errorf("agent help missing subcommands:\n%s", agentOut)
	}

	// 3. With TechCatalog
	catalog := TechCatalog{
		"app": TechInfo{
			Summary:     "Overridden Summary",
			Description: "Overridden Description",
			Args:        []ArgSpec{{Name: "<required-arg>", Description: "The one required argument"}},
			MutatesDB:   true,
			AutoBackup:  true,
			Metadata: map[string]string{
				"custom_key": "custom_val",
			},
		},
	}

	catOut := RenderAgentHelp(root, catalog)
	if !strings.Contains(catOut, "summary: Overridden Summary") || !strings.Contains(catOut, "mutates_db: true") {
		t.Errorf("techCatalog not reflected in agent output:\n%s", catOut)
	}
	if !strings.Contains(catOut, "\nmetadata:\n  custom_key: custom_val\n") {
		t.Errorf("metadata not nested under a metadata: block in agent output:\n%s", catOut)
	}
}

func TestRenderAgentHelpListsTheWholeSubtree(t *testing.T) {
	// One request for help has to describe everything below the command, as the
	// human tree does: an agent that sees only the next level down needs a further
	// call per group to learn what the CLI offers.
	root := buildSampleCommandHierarchy()

	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "the root lists every level",
			path: "app",
			want: "subcommands:\n" +
				"  - playlist: Inspect and manage playlists\n" +
				"    - create <name>: Create a playlist\n" +
				"    - list: Display all playlists\n" +
				"    - track: Manage playlist track memberships\n" +
				"      - add <pl|id> <tr|id|path...>: Add track to playlist\n" +
				"      - rm <pl|id> <tr|id|path...>: Remove track from playlist\n" +
				"  - track: Manage audio files\n" +
				"    - add <path...>: Import audio file\n" +
				"flags:\n",
		},
		{
			name: "a group lists its own subtree from the first level",
			path: "app playlist",
			want: "subcommands:\n" +
				"  - create <name>: Create a playlist\n" +
				"  - list: Display all playlists\n" +
				"  - track: Manage playlist track memberships\n" +
				"    - add <pl|id> <tr|id|path...>: Add track to playlist\n" +
				"    - rm <pl|id> <tr|id|path...>: Remove track from playlist\n" +
				"flags:\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := RenderAgentHelp(findCommand(t, root, tt.path), nil)
			if !strings.Contains(out, tt.want) {
				t.Errorf("agent help does not list the subtree as\n%s\ngot:\n%s", tt.want, out)
			}
		})
	}

	t.Run("a leaf has no subcommands block", func(t *testing.T) {
		out := RenderAgentHelp(findCommand(t, root, "app playlist list"), nil)
		if strings.Contains(out, "subcommands:") {
			t.Errorf("a leaf command reported subcommands:\n%s", out)
		}
	})

	t.Run("a nested command takes its summary from the catalog", func(t *testing.T) {
		catalog := TechCatalog{"app playlist track add": TechInfo{Summary: "Catalog summary for add"}}
		out := RenderAgentHelp(root, catalog)
		if !strings.Contains(out, "      - add <pl|id> <tr|id|path...>: Catalog summary for add\n") {
			t.Errorf("catalog summary did not reach a nested subcommand:\n%s", out)
		}
	})

}

func TestRenderAgentHelpUsageLineAdvertisesSubcommands(t *testing.T) {
	// The human usage line says when a command takes a subcommand, and the agent
	// line has to say the same: it is the only syntax summary on the screen.
	root := buildSampleCommandHierarchy()

	tests := []struct {
		name string
		path string
		want string
	}{
		{"the root", "app", "usage: app [flags] [command]\n"},
		{"a group", "app playlist", "usage: app playlist [flags] [command]\n"},
		{"a leaf", "app playlist list", "usage: app playlist list [flags]\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := findCommand(t, root, tt.path)

			agent := RenderAgentHelp(cmd, nil)
			if !strings.Contains(agent, "\n"+tt.want) {
				t.Errorf("agent help does not carry %q:\n%s", tt.want, agent)
			}

			human := RenderTreeUsage(cmd, nil, TreeOptions{TerminalWidth: 200})
			if !strings.Contains(human, "Usage:\n  "+strings.TrimPrefix(tt.want, "usage: ")) {
				t.Errorf("the human usage line disagrees with the agent one %q:\n%s", tt.want, human)
			}
		})
	}
}

func TestRenderAgentHelpStatesOnlyDefaultsThatAreSet(t *testing.T) {
	// A default equal to the type's zero value says nothing the type does not, so
	// pflag leaves it out of the human screen and the agent screen follows.
	root := &cobra.Command{Use: "app", Short: "App"}
	root.Flags().Bool("force", false, "Force it")
	root.Flags().String("name", "", "Name to use")
	root.Flags().Int("retries", 0, "Retries before giving up")
	root.Flags().Duration("wait", 0, "Time to wait")
	root.Flags().StringSlice("tag", nil, "Tags to apply")
	root.Flags().String("mode", "", "Mode (default mode is fast)")
	root.Flags().StringP("config", "c", "cfg.yaml", "Config path")
	root.Flags().Int("workers", 4, "Parallel workers")
	root.Flags().Bool("color", true, "Colour the output")

	out := RenderAgentHelp(root, nil)

	for _, want := range []string{
		"  --force bool: Force it\n",
		"  --name string: Name to use\n",
		"  --retries int: Retries before giving up\n",
		"  --wait duration: Time to wait\n",
		"  --tag stringSlice: Tags to apply\n",
		// A usage text that happens to speak of a default is not a default.
		"  --mode string: Mode (default mode is fast)\n",
		"  -c, --config string: Config path (default: \"cfg.yaml\")\n",
		"  --workers int: Parallel workers (default: \"4\")\n",
		"  --color bool: Colour the output (default: \"true\")\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("agent flags missing the line %q:\n%s", want, out)
		}
	}
}

func TestRenderAgentHelpIncludesPersistentAndInheritedFlags(t *testing.T) {
	// cobra's Flags() does not merge persistent flags; only LocalFlags() and
	// InheritedFlags() call mergePersistentFlags. Rendering straight off Flags()
	// therefore drops persistent flags whenever nothing has merged them yet,
	// which is every direct call that has not gone through Execute.
	root := &cobra.Command{Use: "app", Short: "App"}
	root.PersistentFlags().StringP("config", "c", "cfg.yaml", "Config path")

	child := &cobra.Command{Use: "child", Short: "Child"}
	child.Flags().Bool("force", false, "Force it")
	root.AddCommand(child)

	t.Run("own persistent flag on the root", func(t *testing.T) {
		out := RenderAgentHelp(root, nil)
		if !strings.Contains(out, "--config") {
			t.Errorf("persistent flag missing from agent output:\n%s", out)
		}
	})

	t.Run("inherited flag on a subcommand", func(t *testing.T) {
		out := RenderAgentHelp(child, nil)
		if !strings.Contains(out, "--force") {
			t.Errorf("local flag missing from agent output:\n%s", out)
		}
		if !strings.Contains(out, "--config") {
			t.Errorf("inherited flag missing from agent output:\n%s", out)
		}
	})

	t.Run("first render matches later ones", func(t *testing.T) {
		// Collecting flags merges cobra's persistent flag sets, which flips
		// HasAvailableFlags and so changes UseLine. Unless that happens before the
		// usage line is built, the first render differs from every later one.
		fresh := &cobra.Command{Use: "app", Short: "App"}
		fresh.PersistentFlags().String("token", "", "API token")

		first := RenderAgentHelp(fresh, nil)
		second := RenderAgentHelp(fresh, nil)
		if first != second {
			t.Errorf("render is not idempotent:\n--- first ---\n%s\n--- second ---\n%s", first, second)
		}
	})

	t.Run("agrees with the human renderer", func(t *testing.T) {
		// Both renderers must report the same set of applicable flags.
		fresh := &cobra.Command{Use: "app", Short: "App"}
		fresh.PersistentFlags().String("token", "", "API token")
		freshChild := &cobra.Command{Use: "child", Short: "Child"}
		fresh.AddCommand(freshChild)

		agent := RenderAgentHelp(freshChild, nil)
		human := RenderTreeHelp(freshChild, nil, TreeOptions{})
		if strings.Contains(human, "--token") != strings.Contains(agent, "--token") {
			t.Errorf("renderers disagree on --token\n--- agent ---\n%s\n--- human ---\n%s", agent, human)
		}
	})
}

func TestRenderersReportPflagGlobals(t *testing.T) {
	// Cobra folds pflag.CommandLine into every root's persistent flags, so a flag
	// registered on pflag's global set really is accepted by the CLI. Help must
	// therefore list it: hiding it would document an interface the binary does not
	// have. Do not "fix" this by filtering. Note this covers pflag's global set,
	// not the standard library's flag package, which cobra never consults.
	saved := pflag.CommandLine
	pflag.CommandLine = pflag.NewFlagSet("test", pflag.ContinueOnError)
	t.Cleanup(func() { pflag.CommandLine = saved })
	pflag.String("injected-global", "", "Registered on pflag.CommandLine")

	root := &cobra.Command{Use: "app", Short: "App"}
	root.Flags().String("declared", "", "Declared by the author")

	human := RenderTreeHelp(root, nil, TreeOptions{TerminalWidth: 200})
	agent := RenderAgentHelp(root, nil)

	for name, out := range map[string]string{"human": human, "agent": agent} {
		if !strings.Contains(out, "--declared") {
			t.Errorf("%s output dropped the author's own flag:\n%s", name, out)
		}
		if !strings.Contains(out, "--injected-global") {
			t.Errorf("%s output hid a pflag global the CLI actually accepts:\n%s", name, out)
		}
	}
}

func TestRenderAgentHelpIsAlwaysComplete(t *testing.T) {
	// The agent-mode contract is full content, so no terminal size may touch it.
	long := strings.Repeat("word ", 200)
	root := &cobra.Command{Use: "app", Short: long, Run: func(*cobra.Command, []string) {}}

	withNonTerminalStdout(t)
	t.Setenv("COLUMNS", "")
	want := RenderAgentHelp(root, nil)
	if !strings.Contains(want, strings.TrimSpace(long)) {
		t.Errorf("agent output lost content:\n%s", want)
	}
	for _, columns := range []string{"1", "20", "80", "500"} {
		t.Setenv("COLUMNS", columns)
		if got := RenderAgentHelp(root, nil); got != want {
			t.Errorf("COLUMNS=%s changed agent output:\n%s", columns, got)
		}
	}
}

func TestRenderAgentHelpKeepsEveryLineParseable(t *testing.T) {
	// Cobra's generated completion help is the input no consumer can edit: blank
	// lines, headings and tab-indented commands.
	root := &cobra.Command{Use: "app", Run: func(*cobra.Command, []string) {}}
	root.Flags().String("mode", "", "first line\n\tsecond line")
	root.AddCommand(leafCommand("child", "Child"))
	root.InitDefaultCompletionCmd()
	bash := findCommand(t, root, "app completion bash")
	catalog := TechCatalog{"app": {
		Summary:     "one\ntwo",
		Description: "three\n\n\tfour",
		Args:        []ArgSpec{{Name: "<a>", Description: "five\nsix"}},
		Metadata:    map[string]string{"key": "seven\neight"},
	}}

	screens := map[string]string{"generated": RenderAgentHelp(bash, nil), "catalog": RenderAgentHelp(root, catalog)}
	for name, out := range screens {
		if strings.Contains(out, "\t") {
			t.Errorf("%s: raw tab in agent output:\n%s", name, out)
		}
		if strings.Contains(out, "\n\n") {
			t.Errorf("%s: blank line in agent output:\n%s", name, out)
		}
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			isIndented := strings.HasPrefix(line, agentListIndent)
			if _, _, isKey := strings.Cut(line, ":"); !isKey && !isIndented {
				t.Errorf("%s: line is neither a key nor indented: %q", name, line)
			}
		}
	}

	for _, want := range []string{
		"summary: one\n  two\n",
		"description: three\n  four\n",
		"  - <a>: five\n    six\n",
		"  key: seven\n    eight\n",
		"  --mode string: first line\n    second line\n",
	} {
		if !strings.Contains(screens["catalog"], want) {
			t.Errorf("missing %q in:\n%s", want, screens["catalog"])
		}
	}

	for _, word := range strings.Fields(bash.Long) {
		if !strings.Contains(screens["generated"], word) {
			t.Errorf("generated help lost %q", word)
		}
	}
}

func TestRenderAgentHelpMetadataIsNested(t *testing.T) {
	root := &cobra.Command{Use: "app", Short: "Sample CLI application"}
	catalog := TechCatalog{
		"app": TechInfo{
			Summary: "Sample CLI application",
			// "usage" and "summary" deliberately collide with reserved top-level keys.
			Metadata: map[string]string{
				"usage":   "42 calls/min",
				"summary": "quota exhausted",
				"region":  "us-east-1",
			},
		},
	}

	out := RenderAgentHelp(root, catalog)

	if !strings.Contains(out, "\nmetadata:\n") {
		t.Fatalf("expected a nested metadata: block, got:\n%s", out)
	}

	nested := []string{
		"\n  region: us-east-1\n",
		"\n  summary: quota exhausted\n",
		"\n  usage: 42 calls/min\n",
	}
	for _, want := range nested {
		if !strings.Contains(out, want) {
			t.Errorf("expected nested metadata entry %q, got:\n%s", want, out)
		}
	}

	// Nesting exists so a metadata key can never shadow or duplicate a reserved key.
	for _, key := range []string{"command", "summary", "usage"} {
		if n := countTopLevelKeys(out, key); n != 1 {
			t.Errorf("expected exactly one top-level %q line, got %d in:\n%s", key, n, out)
		}
	}
	if strings.Contains(out, "\nusage: 42 calls/min\n") {
		t.Errorf("metadata value leaked into the top-level usage key:\n%s", out)
	}
	if strings.Contains(out, "\nsummary: quota exhausted\n") {
		t.Errorf("metadata value leaked into the top-level summary key:\n%s", out)
	}
}

func TestRenderAgentHelpMetadataIsDeterministic(t *testing.T) {
	// Keys are declared out of alphabetical order so a sorted render is not
	// accidentally satisfied by insertion order.
	sortedKeys := []string{"alpha_key", "beta_key", "delta_key", "gamma_key", "zeta_key"}
	catalog := TechCatalog{
		"app": TechInfo{
			Summary: "Sample CLI application",
			Metadata: map[string]string{
				"zeta_key":  "5",
				"gamma_key": "3",
				"alpha_key": "1",
				"delta_key": "4",
				"beta_key":  "2",
			},
		},
	}

	root := buildSampleCommandHierarchy()
	first := RenderAgentHelp(root, catalog)

	// Go randomizes map iteration per range statement, so repeated renders of the
	// same input surface any ordering instability with near certainty.
	const renders = 50
	for i := 1; i < renders; i++ {
		if got := RenderAgentHelp(root, catalog); got != first {
			t.Fatalf("render %d differs from render 0:\n--- first ---\n%s\n--- got ---\n%s", i, first, got)
		}
	}

	prev := -1
	for _, k := range sortedKeys {
		at := strings.Index(first, "\n  "+k+": ")
		if at < 0 {
			t.Fatalf("metadata key %q missing from output:\n%s", k, first)
		}
		if at < prev {
			t.Errorf("metadata key %q is out of alphabetical order:\n%s", k, first)
		}
		prev = at
	}
}

func TestRenderAgentHelpRendersArguments(t *testing.T) {
	root := buildSampleCommandHierarchy()
	create := findCommand(t, root, "app playlist create")
	cat := TechCatalog{
		"app playlist create": TechInfo{Args: []ArgSpec{
			{Name: "<name>", Description: "Name of the new playlist"},
			{Name: "[parent]"},
		}},
	}

	out := RenderAgentHelp(create, cat)

	want := "args:\n  - <name>: Name of the new playlist\n  - [parent]\n"
	if !strings.Contains(out, want) {
		t.Errorf("agent output missing the args block %q:\n%s", want, out)
	}
}

func TestRenderAgentHelpReportsValidArgsSeparately(t *testing.T) {
	// ValidArgs is cobra's enum of accepted values for the first positional
	// argument, not the argument list, and CompletionWithDesc packs a description
	// behind a tab.
	cmd := &cobra.Command{
		Use:       "create <name>",
		Short:     "Create a playlist",
		ValidArgs: []cobra.Completion{cobra.CompletionWithDesc("alpha", "the alpha kind"), "beta"},
	}
	cat := TechCatalog{"create": TechInfo{Args: []ArgSpec{{Name: "<name>", Description: "Name of the new playlist"}}}}

	out := RenderAgentHelp(cmd, cat)

	if strings.Contains(out, "\t") {
		t.Errorf("agent output leaks a raw tab from ValidArgs:\n%q", out)
	}
	want := "valid_args:\n  - alpha: the alpha kind\n  - beta\n"
	if !strings.Contains(out, want) {
		t.Errorf("agent output missing the valid_args block %q:\n%s", want, out)
	}
	if !strings.Contains(out, "args:\n  - <name>: Name of the new playlist\n") {
		t.Errorf("catalog arguments must stay under args:, not valid_args::\n%s", out)
	}
}

func TestRenderAgentHelpReportsDeprecation(t *testing.T) {
	old := &cobra.Command{
		Use:        "old <id>",
		Short:      "A superseded command",
		Deprecated: "use \"app new\" instead",
		Run:        func(*cobra.Command, []string) {},
	}

	out := RenderAgentHelp(old, nil)
	if want := "deprecated: use \"app new\" instead\n"; !strings.Contains(out, want) {
		t.Errorf("agent output missing %q:\n%s", want, out)
	}

	current := &cobra.Command{Use: "new", Short: "The replacement", Run: func(*cobra.Command, []string) {}}
	if got := RenderAgentHelp(current, nil); strings.Contains(got, "deprecated") {
		t.Errorf("a command that is not deprecated must carry no deprecated key:\n%s", got)
	}
}

func TestRenderAgentHelpRendersEnvironmentVariables(t *testing.T) {
	root := buildSampleCommandHierarchy()
	catalog := TechCatalog{
		"app": {
			Env: []EnvSpec{
				{Name: "APP_TOKEN", Description: "Bearer token for API access"},
				{Name: "APP_PORT", Description: "Port to listen on"},
			},
		},
	}

	out := RenderAgentHelp(root, catalog)
	want := "env:\n  - APP_TOKEN: Bearer token for API access\n  - APP_PORT: Port to listen on\n"
	if !strings.Contains(out, want) {
		t.Errorf("agent output missing env block:\nwant:\n%s\ngot:\n%s", want, out)
	}
}

func TestRenderAgentHelpRendersQuickstart(t *testing.T) {
	root := buildSampleCommandHierarchy()
	catalog := TechCatalog{
		"app": {
			Quickstart: []QuickstartItem{
				{Command: "app server start", Comment: "run server in foreground"},
				{Command: "app secret set", Comment: "# set secret"},
				{Command: "app no-desc", Comment: ""},
			},
		},
	}

	out := RenderAgentHelp(root, catalog)
	want := "quickstart:\n  - app server start: run server in foreground\n  - app secret set: set secret\n  - app no-desc\n"
	if !strings.Contains(out, want) {
		t.Errorf("agent output missing quickstart block:\nwant:\n%s\ngot:\n%s", want, out)
	}
}

func TestRenderAgentHelpEnvWithoutDescription(t *testing.T) {
	root := buildSampleCommandHierarchy()
	catalog := TechCatalog{
		"app": {
			Env: []EnvSpec{
				{Name: "APP_SECRET", Description: ""},
			},
		},
	}

	out := RenderAgentHelp(root, catalog)
	want := "env:\n  - APP_SECRET\n"
	if !strings.Contains(out, want) {
		t.Errorf("agent help missing descriptionless env var:\nwant:\n%s\ngot:\n%s", want, out)
	}
}

func TestRenderAgentHelpQuickstartBareHashComment(t *testing.T) {
	root := buildSampleCommandHierarchy()
	catalog := TechCatalog{
		"app": {
			Quickstart: []QuickstartItem{
				{Command: "app run", Comment: "#"},
			},
		},
	}

	out := RenderAgentHelp(root, catalog)
	want := "quickstart:\n  - app run\n"
	if !strings.Contains(out, want) {
		t.Errorf("agent help with bare '#' comment should render without comment:\nwant:\n%s\ngot:\n%s", want, out)
	}
}
