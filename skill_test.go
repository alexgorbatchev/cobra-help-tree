package cobrahelptree

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// sampleSource points the sample CLI at the repository publishing its skill. The
// branch is deliberately not "main", so a renderer that assumes one is caught.
var sampleSource = SkillSource{Repository: "acme/app-cli", Branch: "trunk"}

// sampleInstructions is what the skill command of the sample CLI, whose root is
// "app", prints for sampleSource, byte for byte.
const sampleInstructions = "Install the app skill using the Skills CLI:\n" +
	"\n" +
	"  npx skills add acme/app-cli --skill app\n" +
	"\n" +
	"Skill:\n" +
	"\n" +
	"  https://github.com/acme/app-cli/tree/trunk/skills/app\n"

const sampleSkillAlert = "ALERT: Agents must read `AGENT=1 app skill` before using this tool.\n"

// setupWithSkill installs the help screens and the sample skill source on a fresh
// sample hierarchy.
func setupWithSkill(t *testing.T) *cobra.Command {
	t.Helper()

	root := buildSampleCommandHierarchy()
	if err := SetupWithOptions(root, HelpOptions{Skill: sampleSource}); err != nil {
		t.Fatalf("SetupWithOptions: %v", err)
	}
	return root
}

func TestSkillCommandPrintsTheInstallInstructions(t *testing.T) {
	// An agent and a person get the same instructions, so both modes print the
	// same bytes: no alert, no key-value reformatting.
	for _, agentEnv := range []string{"0", "1"} {
		t.Run("AGENT="+agentEnv, func(t *testing.T) {
			t.Setenv("AGENT", agentEnv)

			// No SetOut here on purpose: the stream the command falls back to is what
			// is under test.
			root := setupWithSkill(t)
			root.SetArgs([]string{"skill"})

			var execErr error
			stdout, stderr := captureStdio(t, func() {
				execErr = root.Execute()
			})
			if execErr != nil {
				t.Fatalf("skill: %v", execErr)
			}

			if stdout != sampleInstructions {
				t.Errorf("skill printed %q, want %q", stdout, sampleInstructions)
			}
			if stderr != "" {
				t.Errorf("skill wrote to stderr: %q", stderr)
			}
		})
	}
}

func TestSkillCommandNamesTheRootCommand(t *testing.T) {
	// The skill is published under the CLI's own name, so the instructions follow
	// the root command rather than the repository.
	t.Setenv("AGENT", "0")

	root := buildTwoCommandRoot()
	root.Use = "other-tool [flags]"
	if err := SetupWithOptions(root, HelpOptions{Skill: SkillSource{Repository: "acme/tools", Branch: "main"}}); err != nil {
		t.Fatalf("SetupWithOptions: %v", err)
	}
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"skill"})
	if err := root.Execute(); err != nil {
		t.Fatalf("skill: %v", err)
	}

	want := "Install the other-tool skill using the Skills CLI:\n\n" +
		"  npx skills add acme/tools --skill other-tool\n\n" +
		"Skill:\n\n" +
		"  https://github.com/acme/tools/tree/main/skills/other-tool\n"
	if got := out.String(); got != want {
		t.Errorf("skill printed %q, want %q", got, want)
	}
}

func TestSkillCommandRejectsArguments(t *testing.T) {
	t.Setenv("AGENT", "0")

	root := setupWithSkill(t)
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"skill", "extra"})

	if err := root.Execute(); err == nil {
		t.Fatal("skill accepted a positional argument")
	}
	if strings.Contains(out.String(), "npx skills add") {
		t.Errorf("skill printed the instructions despite the rejected argument:\n%s", out.String())
	}
}

func TestSkillCommandReturnsAWriteFailure(t *testing.T) {
	t.Setenv("AGENT", "0")

	root := setupWithSkill(t)
	root.SetOut(failingWriter{err: io.ErrClosedPipe})
	root.SetErr(io.Discard)
	root.SetArgs([]string{"skill"})

	err := root.Execute()
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("skill returned %v, want the write failure %v", err, io.ErrClosedPipe)
	}
	if !strings.HasPrefix(err.Error(), "writing the skill: ") {
		t.Errorf("error %q does not say what failed", err)
	}
}

func TestSkillSourceValidate(t *testing.T) {
	tests := []struct {
		name    string
		src     SkillSource
		wantErr string
	}{
		{"the zero value", SkillSource{}, ""},
		{"a full source", SkillSource{Repository: "acme/app-cli", Branch: "main"}, ""},
		{"a branch containing a slash", SkillSource{Repository: "acme/app-cli", Branch: "release/v3"}, ""},
		{"a branch without a repository", SkillSource{Branch: "main"}, "Skill.Repository"},
		{"a repository without a branch", SkillSource{Repository: "acme/app-cli"}, "Skill.Branch"},
		{"a branch with whitespace", SkillSource{Repository: "acme/app-cli", Branch: "my branch"}, "Skill.Branch"},
		{"a repository without an owner segment", SkillSource{Repository: "app-cli", Branch: "main"}, "Skill.Repository"},
		{"an empty owner", SkillSource{Repository: "/app-cli", Branch: "main"}, "Skill.Repository"},
		{"an empty repository name", SkillSource{Repository: "acme/", Branch: "main"}, "Skill.Repository"},
		{"a lone slash", SkillSource{Repository: "/", Branch: "main"}, "Skill.Repository"},
		{"an extra segment", SkillSource{Repository: "acme/app-cli/skills", Branch: "main"}, "Skill.Repository"},
		{"a doubled slash", SkillSource{Repository: "acme//app-cli", Branch: "main"}, "Skill.Repository"},
		{"a URL", SkillSource{Repository: "https://github.com/acme/app-cli", Branch: "main"}, "Skill.Repository"},
		{"a space inside", SkillSource{Repository: "acme/app cli", Branch: "main"}, "Skill.Repository"},
		{"a trailing newline", SkillSource{Repository: "acme/app-cli\n", Branch: "main"}, "Skill.Repository"},
		{"a leading tab", SkillSource{Repository: "\tacme/app-cli", Branch: "main"}, "Skill.Repository"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.src.Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() accepted %+v", tt.src)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not name %s", err, tt.wantErr)
			}
		})
	}
}

func TestSetupWithOptionsRejectsAnInvalidSkillSource(t *testing.T) {
	t.Setenv("AGENT", "0")
	t.Setenv("COLUMNS", "200")

	root := buildTwoCommandRoot()
	err := SetupWithOptions(root, HelpOptions{Skill: SkillSource{Repository: "acme"}})
	if err == nil {
		t.Fatal("SetupWithOptions accepted a partial skill source")
	}
	if !strings.Contains(err.Error(), "Skill.Repository") {
		t.Errorf("error %q does not name the offending field", err)
	}

	for _, sub := range root.Commands() {
		if isSkillCommand(sub) {
			t.Error("a rejected skill source still added the skill command")
		}
	}
	// A rejected call must not install a help function, leaving cobra's default.
	if out := helpOutput(t, root); strings.Contains(out, "├─ add") {
		t.Errorf("rejected skill source still installed the tree help function:\n%s", out)
	}
}

func TestSetupWithoutASkillSourceAddsNoSkillCommand(t *testing.T) {
	root := buildSampleCommandHierarchy()
	if err := SetupWithOptions(root, HelpOptions{}); err != nil {
		t.Fatalf("SetupWithOptions: %v", err)
	}
	for _, sub := range root.Commands() {
		if sub.Name() == skillCommandName {
			t.Errorf("the zero SkillSource added a %q command", sub.CommandPath())
		}
	}
}

func TestSkillCommandIsListedInBothModes(t *testing.T) {
	root := setupWithSkill(t)

	screens := map[string]string{
		"tree":  FormatCommandTree(root, TreeOptions{TerminalWidth: 200}),
		"agent": RenderAgentHelp(root, nil),
	}
	for name, screen := range screens {
		if !slices.Contains(listedCommands(screen), "skill") {
			t.Errorf("%s screen does not list the skill command:\n%s", name, screen)
		}
	}
}

func TestHideGeneratedCommandsHidesTheSkillCommandFromHumanScreens(t *testing.T) {
	// The skill command is generated by this library for agents to run, as the
	// completion command is generated by cobra for shells to run, so the option
	// that keeps a human tree to the CLI's own commands drops both.
	root := buildTwoCommandRoot()
	if err := SetupWithOptions(root, HelpOptions{Skill: sampleSource}); err != nil {
		t.Fatalf("SetupWithOptions: %v", err)
	}
	root.InitDefaultCompletionCmd()

	hide := TreeOptions{TerminalWidth: 200, HideGeneratedCommands: true}
	want := []string{"add", "rm"}
	for name, screen := range map[string]string{
		"tree":  FormatCommandTree(root, hide),
		"usage": RenderTreeUsage(root, nil, hide),
	} {
		if got := listedCommands(screen); !slices.Equal(got, want) {
			t.Errorf("%s screen lists %v, want %v:\n%s", name, got, want, screen)
		}
	}

	t.Run("agent output keeps listing it", func(t *testing.T) {
		if got := listedCommands(RenderAgentHelp(root, nil)); !slices.Contains(got, "skill") {
			t.Errorf("agent screen lists %v, want the skill command among them", got)
		}
	})

	t.Run("the command still runs", func(t *testing.T) {
		t.Setenv("AGENT", "0")

		hidden := buildTwoCommandRoot()
		if err := SetupWithOptions(hidden, HelpOptions{Skill: sampleSource, Tree: TreeOptions{HideGeneratedCommands: true}}); err != nil {
			t.Fatalf("SetupWithOptions: %v", err)
		}
		out := new(bytes.Buffer)
		hidden.SetOut(out)
		hidden.SetErr(out)
		hidden.SetArgs([]string{"skill"})
		if err := hidden.Execute(); err != nil {
			t.Fatalf("skill: %v", err)
		}
		if out.String() != sampleInstructions {
			t.Errorf("hidden skill command printed %q, want %q", out.String(), sampleInstructions)
		}
	})

	t.Run("a skill command of the CLI's own stays listed", func(t *testing.T) {
		own := buildTwoCommandRoot()
		own.AddCommand(leafCommand("skill", "Manage skills"))
		if got := listedCommands(FormatCommandTree(own, hide)); !slices.Contains(got, "skill") {
			t.Errorf("tree lists %v, want the CLI's own skill command among them", got)
		}
	})
}

func TestAgentHelpStartsWithTheSkillAlert(t *testing.T) {
	t.Setenv("AGENT", "1")

	// Every screen an agent can reach, the generated commands and the screen that
	// follows a mistake included, because the alert is only useful if it cannot be
	// missed.
	tests := []struct {
		name string
		args []string
	}{
		{"the root", []string{"--help"}},
		{"a group", []string{"playlist", "--help"}},
		{"a leaf", []string{"playlist", "list", "--help"}},
		{"the skill command", []string{"skill", "--help"}},
		{"the generated completion group", []string{"completion", "--help"}},
		{"a generated completion command", []string{"completion", "bash", "--help"}},
		{"the generated help command", []string{"help", "playlist"}},
		{"the screen after an unknown flag", []string{"playlist", "list", "--bogus"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupWithSkill(t)
			// The usage screen follows cobra's own "Error:" line, so that line is
			// silenced to leave the screen as the whole output.
			root.SilenceErrors = true
			out := new(bytes.Buffer)
			root.SetOut(out)
			root.SetErr(out)
			root.SetArgs(tt.args)

			// The unknown flag case fails by design; the screen is what matters.
			_ = root.Execute()

			if !strings.HasPrefix(out.String(), sampleSkillAlert+"command: app") {
				t.Errorf("screen does not start with the alert followed by the command:\n%s", out.String())
			}
			if strings.Count(out.String(), "ALERT:") != 1 {
				t.Errorf("screen repeats the alert:\n%s", out.String())
			}
		})
	}
}

func TestSkillAlertIsAbsentWithoutTheSkillCommand(t *testing.T) {
	t.Setenv("AGENT", "1")

	t.Run("no skill configured", func(t *testing.T) {
		root := buildSampleCommandHierarchy()
		if err := Setup(root); err != nil {
			t.Fatalf("Setup: %v", err)
		}
		if out := helpOutput(t, root); strings.Contains(out, "ALERT") {
			t.Errorf("alert printed for a CLI with no skill:\n%s", out)
		}
	})

	t.Run("a skill command of the CLI's own", func(t *testing.T) {
		// The alert promises the document this library prints. A command that only
		// shares the name makes no such promise.
		root := buildSampleCommandHierarchy()
		root.AddCommand(leafCommand("skill", "Manage skills"))
		if out := RenderAgentHelp(root, nil); strings.Contains(out, "ALERT") {
			t.Errorf("alert printed for a skill command this library did not add:\n%s", out)
		}
	})
}

func TestSkillAlertIsForAgentsOnly(t *testing.T) {
	tests := []struct {
		name     string
		agentEnv string
		opt      HelpOptions
		args     []string
		want     string
	}{
		{"human help", "0", HelpOptions{Skill: sampleSource}, []string{"--help"}, "Available Commands:"},
		{"agent mode disabled", "1", HelpOptions{Skill: sampleSource, DisableAgent: true}, []string{"--help"}, "Available Commands:"},
		{"the version", "1", HelpOptions{Skill: sampleSource}, []string{"--version"}, "app version 1.2.3\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("AGENT", tt.agentEnv)
			t.Setenv("COLUMNS", "200")

			root := buildSampleCommandHierarchy()
			root.Version = "1.2.3"
			if err := SetupWithOptions(root, tt.opt); err != nil {
				t.Fatalf("SetupWithOptions: %v", err)
			}
			out := new(bytes.Buffer)
			root.SetOut(out)
			root.SetErr(out)
			root.SetArgs(tt.args)
			if err := root.Execute(); err != nil {
				t.Fatalf("%v: %v", tt.args, err)
			}

			if !strings.Contains(out.String(), tt.want) {
				t.Errorf("output missing %q:\n%s", tt.want, out.String())
			}
			if strings.Contains(out.String(), "ALERT") {
				t.Errorf("alert printed outside agent help:\n%s", out.String())
			}
		})
	}
}

func TestSetupWithSkillRejectsACommandThatCannotCarryIt(t *testing.T) {
	t.Setenv("AGENT", "0")
	t.Setenv("COLUMNS", "200")

	tests := []struct {
		name    string
		build   func() (target, root *cobra.Command)
		wantErr string
	}{
		{
			name: "a root that already has a skill command",
			build: func() (*cobra.Command, *cobra.Command) {
				root := buildTwoCommandRoot()
				root.AddCommand(leafCommand("skill", "Manage skills"))
				return root, root
			},
			wantErr: "already has a skill command",
		},
		{
			name: "a root with a command aliased to skill",
			build: func() (*cobra.Command, *cobra.Command) {
				root := buildTwoCommandRoot()
				aliased := leafCommand("guide", "Print the guide")
				aliased.Aliases = []string{"skill"}
				root.AddCommand(aliased)
				return root, root
			},
			wantErr: "already has a skill command",
		},
		{
			name: "a command below the root",
			build: func() (*cobra.Command, *cobra.Command) {
				root := buildTwoCommandRoot()
				group := &cobra.Command{Use: "group", Short: "A group"}
				group.AddCommand(leafCommand("child", "A child"))
				root.AddCommand(group)
				return group, root
			},
			wantErr: "root command",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, root := tt.build()

			err := SetupWithOptions(target, HelpOptions{Skill: sampleSource})
			if err == nil {
				t.Fatal("SetupWithOptions accepted a command that cannot carry the skill")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not say %q", err, tt.wantErr)
			}

			// A rejected call must not install a help function, leaving cobra's default.
			if out := helpOutput(t, root); strings.Contains(out, "├─ add") {
				t.Errorf("rejected skill still installed the tree help function:\n%s", out)
			}
		})
	}
}

// buildSkillFixture returns a small CLI holding one of everything a skill has to
// mention and one of everything it may leave out, with the catalog documenting it.
func buildSkillFixture() (*cobra.Command, TechCatalog) {
	root := &cobra.Command{Use: "app", Short: "App"}
	root.PersistentFlags().StringP("config", "c", "", "Config path")

	create := leafCommand("create <name>", "Create a user")
	create.Flags().Bool("admin", false, "Grant admin rights")
	create.Flags().Int("quota", 5, "Disk quota in GB")
	create.Flags().String("trace", "", "Internal tracing")
	// MarkHidden fails only for a flag that does not exist, and this one was just defined.
	_ = create.Flags().MarkHidden("trace")

	user := &cobra.Command{Use: "user", Short: "Manage users"}
	user.AddCommand(create)
	root.AddCommand(user)

	internal := leafCommand("internal", "Not for users")
	internal.Hidden = true
	root.AddCommand(internal)

	old := leafCommand("old", "Superseded")
	old.Deprecated = "use user create"
	root.AddCommand(old)

	catalog := TechCatalog{
		"app user create": TechInfo{
			Args: []ArgSpec{{Name: "<name>", Description: "Login name"}},
			Env:  []EnvSpec{{Name: "APP_ROLE", Description: "Role given to new users"}},
		},
	}
	return root, catalog
}

// completeSkillLines is a skill that mentions the whole interface of the fixture,
// one mention per line so a test can take any one of them away. Each flag is
// named on a line that also states its type and, where it has one, its default.
var completeSkillLines = []string{
	"# app",
	"Run app user create <name> to add a user.",
	"Pass --admin (bool) to grant admin rights.",
	"Limit storage with --quota (int, default 5).",
	"Set APP_ROLE to choose the role.",
	"Every command accepts --config (-c, string)",
	"and --help (-h, bool).",
	"app help prints the help of a command.",
	"app completion <shell> prints a shell script.",
}

func TestSkillOmissions(t *testing.T) {
	t.Run("a skill naming the whole interface omits nothing", func(t *testing.T) {
		root, catalog := buildSkillFixture()
		if got := SkillOmissions(root, catalog, strings.Join(completeSkillLines, "\n")); len(got) != 0 {
			t.Errorf("complete skill reported omissions: %q", got)
		}
	})

	t.Run("an empty skill omits the whole interface and nothing hidden", func(t *testing.T) {
		root, catalog := buildSkillFixture()
		want := []string{
			"argument <name> of app user create",
			"command app",
			"command app completion",
			"command app help",
			"command app user",
			"command app user create",
			"environment variable APP_ROLE",
			"flag --admin",
			"flag --config",
			"flag --help",
			"flag --quota",
			"flag -c, the shorthand of --config",
			"flag -h, the shorthand of --help",
		}
		if got := SkillOmissions(root, catalog, ""); !slices.Equal(got, want) {
			t.Errorf("SkillOmissions = %q, want %q", got, want)
		}
	})

	const (
		adminLine      = "Pass --admin (bool) to grant admin rights."
		quotaLine      = "Limit storage with --quota (int, default 5)."
		configLine     = "Every command accepts --config (-c, string)"
		completionLine = "app completion <shell> prints a shell script."

		quotaTypeOmission    = "flag --quota: its type int is not stated on a line that names it"
		quotaDefaultOmission = `flag --quota: its default "5" is not stated on a line that names it`
	)

	// Each case rewrites one line of the complete skill and names the omissions
	// that follow from it.
	tests := []struct {
		name    string
		line    string
		rewrite string
		want    []string
	}{
		{"a command", "Run app user create <name> to add a user.", "Run app user <name> to add a user.", []string{"command app user create"}},
		{"the generated completion command", completionLine, "", []string{"command app completion"}},
		{"the generated help command", "app help prints the help of a command.", "", []string{"command app help"}},
		{"a flag", adminLine, "", []string{"flag --admin"}},
		{"a flag named only inside a longer one", adminLine, "Pass --administrator (bool) to grant admin rights.", []string{"flag --admin"}},
		{"a shorthand", configLine, "Every command accepts --config (string)", []string{"flag -c, the shorthand of --config"}},
		{"a shorthand named only as the start of a word", configLine, "Every command accepts --config (-cfg, string)", []string{"flag -c, the shorthand of --config"}},
		{"an argument", "Run app user create <name> to add a user.", "Run app user create NAME to add a user.", []string{"argument <name> of app user create"}},
		{"an environment variable", "Set APP_ROLE to choose the role.", "Set APP_ROLES to choose the role.", []string{"environment variable APP_ROLE"}},
		{"the type of a flag", adminLine, "Pass --admin to grant admin rights.", []string{"flag --admin: its type bool is not stated on a line that names it"}},
		{"the right type of a flag", quotaLine, "Limit storage with --quota (string, default 5).", []string{quotaTypeOmission}},
		{"a type written inside a longer word", quotaLine, "Limit storage with --quota (integer, default 5).", []string{quotaTypeOmission}},
		{"the default of a flag", quotaLine, "Limit storage with --quota (int).", []string{quotaDefaultOmission}},
		{"the right default of a flag", quotaLine, "Limit storage with --quota (int, default 50).", []string{quotaDefaultOmission}},
		{"a type and default stated on another line", quotaLine, "Limit storage with --quota.\nIt is an int and defaults to 5.", []string{quotaDefaultOmission, quotaTypeOmission}},
	}

	for _, tt := range tests {
		t.Run("omitting "+tt.name, func(t *testing.T) {
			root, catalog := buildSkillFixture()

			lines := slices.Clone(completeSkillLines)
			at := slices.Index(lines, tt.line)
			if at < 0 {
				t.Fatalf("the complete skill has no line %q", tt.line)
			}
			lines[at] = tt.rewrite

			got := SkillOmissions(root, catalog, strings.Join(lines, "\n"))
			if !slices.Equal(got, tt.want) {
				t.Errorf("SkillOmissions = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("a type in another letter case and a second line naming the flag both count", func(t *testing.T) {
		root, catalog := buildSkillFixture()

		lines := slices.Clone(completeSkillLines)
		lines[slices.Index(lines, quotaLine)] = "See --quota below.\n--quota: Int. Default 5."

		if got := SkillOmissions(root, catalog, strings.Join(lines, "\n")); len(got) != 0 {
			t.Errorf("SkillOmissions = %q, want none", got)
		}
	})

	t.Run("generated commands need only their entry points", func(t *testing.T) {
		root := &cobra.Command{Use: "app", Short: "App", Version: "1.0.0"}
		root.AddCommand(leafCommand("list", "List things"))
		if err := SetupWithOptions(root, HelpOptions{Skill: sampleSource}); err != nil {
			t.Fatalf("SetupWithOptions: %v", err)
		}
		minimal := []string{
			"app list",
			"app help [command]",
			"app completion <shell>",
			"app skill",
			"-h, --help bool",
			"-v, --version bool",
		}
		if got := SkillOmissions(root, nil, strings.Join(minimal, "\n")); len(got) != 0 {
			t.Errorf("SkillOmissions = %q, want none", got)
		}
		if got, want := SkillOmissions(root, nil, strings.Join(minimal[1:], "\n")), []string{"command app list"}; !slices.Equal(got, want) {
			t.Errorf("SkillOmissions = %q, want %q", got, want)
		}
	})

	t.Run("a completion command the CLI defines keeps its shell commands", func(t *testing.T) {
		root, catalog := buildSkillFixture()
		root.CompletionOptions.DisableDefaultCmd = true
		completion := &cobra.Command{Use: "completion", Short: "Print completion scripts"}
		completion.AddCommand(leafCommand("bash", "Generate the autocompletion script for Bash"))
		root.AddCommand(completion)

		skill := strings.Join(completeSkillLines, "\n")
		if got, want := SkillOmissions(root, catalog, skill), []string{"command app completion bash"}; !slices.Equal(got, want) {
			t.Errorf("SkillOmissions = %q, want %q", got, want)
		}
		if got := SkillOmissions(root, catalog, skill+"\napp completion bash"); len(got) != 0 {
			t.Errorf("SkillOmissions = %q, want none", got)
		}
	})

	t.Run("a nil command has no interface", func(t *testing.T) {
		if got := SkillOmissions(nil, nil, ""); got != nil {
			t.Errorf("SkillOmissions(nil) = %q, want nil", got)
		}
	})

	t.Run("the skill command is part of the interface", func(t *testing.T) {
		root, catalog := buildSkillFixture()
		skill := strings.Join(completeSkillLines, "\n")
		if err := SetupWithOptions(root, HelpOptions{Catalog: catalog, Skill: sampleSource}); err != nil {
			t.Fatalf("SetupWithOptions: %v", err)
		}
		if got, want := SkillOmissions(root, catalog, skill), []string{"command app skill"}; !slices.Equal(got, want) {
			t.Errorf("SkillOmissions = %q, want %q", got, want)
		}
	})
}
