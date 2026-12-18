package controllers

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/rios0rios0/aisync/internal/domain/commands"
	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
	infraRepos "github.com/rios0rios0/aisync/internal/infrastructure/repositories"
	"github.com/rios0rios0/aisync/internal/infrastructure/services"
	"github.com/rios0rios0/aisync/internal/infrastructure/ui"

	"github.com/rios0rios0/cliforge/pkg/selfupdate"
)

const (
	pollingWatchInterval = 30 * time.Second
	defaultDebounce      = 60 * time.Second
	deviceRenameArgs     = 2

	// RepoOwner is the GitHub owner of the aisync CLI, shared between the passive
	// update check at startup and the `self-update` subcommand to avoid drift.
	RepoOwner = "rios0rios0"
	// RepoName is the GitHub repository name of the aisync CLI.
	RepoName = "aisync"
	// BinaryName is the release asset binary name for the aisync CLI.
	BinaryName = "aisync"

	cmdUseList = "list"

	// excludeFileEnv names a file to read this device's exclusions from
	// instead of the default one.
	excludeFileEnv = "AISYNC_EXCLUDE_FILE"
)

// DefaultRepoPath returns the default aifiles repo location.
// On Windows it uses %APPDATA%\aisync\repo; on other platforms ~/.config/aisync/repo.
func DefaultRepoPath() string {
	return filepath.Join(defaultConfigDir(), "repo")
}

// DefaultExcludePath returns the file holding this device's exclusions:
// AISYNC_EXCLUDE_FILE when set, otherwise "exclude" in aisync's config
// directory, beside key.txt and repo/. It is outside the sync repo, so it is
// never committed or synced.
func DefaultExcludePath() string {
	if path := os.Getenv(excludeFileEnv); path != "" {
		return path
	}
	return filepath.Join(defaultConfigDir(), "exclude")
}

// DefaultConfigPath returns the default config.yaml location inside the repo.
func DefaultConfigPath() string {
	return filepath.Join(DefaultRepoPath(), "config.yaml")
}

// gitRepoProxy delegates all GitRepository calls to an underlying implementation
// that can be swapped at runtime (e.g., when --use-system-git is set).
type gitRepoProxy struct {
	impl repositories.GitRepository
}

func (p *gitRepoProxy) Clone(url, dir, branch string) error { return p.impl.Clone(url, dir, branch) }
func (p *gitRepoProxy) Init(dir string) error               { return p.impl.Init(dir) }
func (p *gitRepoProxy) Open(dir string) error               { return p.impl.Open(dir) }
func (p *gitRepoProxy) Fetch() error                        { return p.impl.Fetch() }
func (p *gitRepoProxy) Pull() error                         { return p.impl.Pull() }
func (p *gitRepoProxy) CommitAll(message string) error      { return p.impl.CommitAll(message) }
func (p *gitRepoProxy) Push() (bool, error)                 { return p.impl.Push() }
func (p *gitRepoProxy) IsClean() (bool, error)              { return p.impl.IsClean() }
func (p *gitRepoProxy) ChangedFiles() ([]string, error)     { return p.impl.ChangedFiles() }
func (p *gitRepoProxy) HasRemote() bool                     { return p.impl.HasRemote() }
func (p *gitRepoProxy) AddRemote(name, url string) error    { return p.impl.AddRemote(name, url) }
func (p *gitRepoProxy) SetConfig(key, value string) error   { return p.impl.SetConfig(key, value) }

// NewExecGitRepository re-exports the infrastructure constructor so that main.go
// can create it when --use-system-git is set.
var NewExecGitRepository = infraRepos.NewExecGitRepository //nolint:gochecknoglobals // re-exported constructor for main.go

// NewRootCommand builds the root cobra command with all subcommands. It returns
// the root command and a function that swaps the git implementation to the
// system git binary (called from PersistentPreRun when --use-system-git is set).
//
//nolint:funlen // composition root: wiring all repositories, services, and commands here is intentional
func NewRootCommand(version string) (*cobra.Command, func(repositories.GitRepository)) {
	// Git repo wrapped in a proxy so --use-system-git can swap the implementation
	// after flag parsing but before any command runs.
	gitProxy := &gitRepoProxy{impl: infraRepos.NewGoGitRepository()}

	// Infrastructure
	configRepo := infraRepos.NewYAMLConfigRepository()
	sourceRepo := infraRepos.NewHTTPSourceRepository()
	manifestRepo := infraRepos.NewJSONManifestRepository()
	stateRepo := infraRepos.NewJSONStateRepository()
	journalRepo := infraRepos.NewJSONJournalRepository(defaultConfigDir())
	toolDetector := services.NewFSToolDetector()
	encryptionSvc := services.NewAgeEncryptionService()
	diffSvc := services.NewFSDiffService()
	secretScanner := services.NewRegexSecretScanner()
	bundleSvc := services.NewTarAgeBundleService(encryptionSvc)
	bundleStateRepo := infraRepos.NewJSONBundleStateRepository(defaultCacheDir())

	forbiddenRepo, ndaChecker := buildNDAStack(encryptionSvc, configRepo)

	// Watch service: fsnotify on desktop, polling on Android
	var watchSvc repositories.WatchService
	if runtime.GOOS == "android" || os.Getenv("ANDROID_ROOT") != "" {
		watchSvc = services.NewPollingWatchService(pollingWatchInterval)
	} else {
		watchSvc = services.NewFSNotifyWatchService()
	}

	// Mergers + Formatter
	hooksMerger := services.NewHooksMerger(nil) // excludes loaded per-pull from config
	settingsMerger := services.NewSettingsMerger()
	atomicApplySvc := services.NewAtomicApplyService(journalRepo, defaultConfigDir())
	formatter := ui.NewLipglossFormatter()

	// Domain commands
	opSecretRepo := infraRepos.NewOpCLISecretRepository()
	sshAliasRepo := infraRepos.NewSSHConfigAliasRepository()
	initCmd := commands.NewInitCommand(
		configRepo,
		stateRepo,
		toolDetector,
		gitProxy,
		encryptionSvc,
		opSecretRepo,
		sshAliasRepo,
	)
	sourceCmd := commands.NewSourceCommand(configRepo, sourceRepo)
	promptSvc := ui.NewHuhPromptService()
	differ := services.NewUnifiedDiffer()
	excludeRepo := infraRepos.NewFileExcludeRepository(DefaultExcludePath())
	personalSyncer := commands.NewPersonalSyncer(
		manifestRepo, encryptionSvc, atomicApplySvc, promptSvc,
		differ, infraRepos.NewExecGitRepoHistory(),
	).WithExcludes(excludeRepo)
	transcriptSvc := services.NewGitTranscriptService(encryptionSvc)
	transcriptSyncer := commands.NewTranscriptSyncer(
		transcriptSvc, infraRepos.NewJSONTranscriptBaseRepository(),
		atomicApplySvc, promptSvc, differ,
	).WithExcludes(excludeRepo)
	pullCmd := commands.NewPullCommand(
		configRepo, stateRepo, sourceRepo, manifestRepo,
		gitProxy, encryptionSvc, personalSyncer, transcriptSyncer,
		hooksMerger, settingsMerger,
		atomicApplySvc, promptSvc,
		bundleSvc, bundleStateRepo,
	).WithExcludes(excludeRepo)
	pushCmd := commands.NewPushCommand(
		configRepo, stateRepo, gitProxy,
		secretScanner, ndaChecker, bundleSvc, personalSyncer, transcriptSyncer,
	)
	syncCmd := commands.NewSyncCommand(pullCmd, pushCmd)
	statusCmd := commands.NewStatusCommand(configRepo, stateRepo, manifestRepo, personalSyncer).
		WithExcludes(excludeRepo)
	diffViewer := ui.NewBubbleteaDiffViewer()
	diffCmd := commands.NewDiffCommand(
		configRepo, sourceRepo, diffSvc, personalSyncer, differ, formatter, diffViewer,
	).WithExcludes(excludeRepo)
	keyCmd := commands.NewKeyCommand(configRepo, encryptionSvc, opSecretRepo)
	rekeyCmd := commands.NewRekeyCommand(configRepo, gitProxy, encryptionSvc, bundleSvc, transcriptSvc)
	deviceCmd := commands.NewDeviceCommand(stateRepo)
	doctorCmd := commands.NewDoctorCommand(configRepo, stateRepo, encryptionSvc, toolDetector, gitProxy, formatter)
	migrateCmd := commands.NewMigrateCommand(configRepo, manifestRepo, sourceRepo)
	ndaCmd := commands.NewNDACommand(configRepo, forbiddenRepo, services.HeuristicCount())
	bundlesPruneCmd := commands.NewPruneBundlesCommand(configRepo, bundleSvc, promptSvc)
	watchCmd := commands.NewWatchCommand(configRepo, watchSvc, pushCmd)

	//nolint:exhaustruct // cobra command does not require all fields
	root := &cobra.Command{
		Use:   "aisync",
		Short: "Sync AI coding assistant configurations across devices",
		Long: `aisync manages AI coding assistant configurations (rules, agents, commands,
hooks, skills, memories, settings) across multiple devices and multiple AI tools.

It pulls shared rules from public external sources, syncs personal configurations
via a Git repository, and encrypts sensitive data with age.

Quick start:
  aisync init
  aisync source add guide --source-repo rios0rios0/guide --branch generated
  aisync pull`,
	}

	root.PersistentFlags().String("repo", DefaultRepoPath(), "path to the aifiles sync repository")
	root.PersistentFlags().String("config", "", "path to config.yaml (default: <repo>/config.yaml)")
	root.PersistentFlags().BoolP("verbose", "v", false, "enable verbose logging")
	root.PersistentFlags().Bool("quiet", false, "suppress non-error output")
	root.PersistentFlags().Bool("force", false, "skip confirmation prompts")
	root.PersistentFlags().Bool("use-system-git", false, "use system git binary instead of built-in go-git")

	root.AddCommand(newFilterSubcmds(encryptionSvc)...)
	root.AddCommand(
		newInitSubcmd(initCmd),
		newSourceSubcmd(sourceCmd),
		newPullSubcmd(pullCmd),
		newPushSubcmd(pushCmd),
		newSyncSubcmd(syncCmd),
		newDiffSubcmd(diffCmd),
		newWatchSubcmd(watchCmd),
		newStatusSubcmd(statusCmd),
		newKeySubcmd(keyCmd, rekeyCmd),
		newDeviceSubcmd(deviceCmd),
		newDoctorSubcmd(doctorCmd),
		newMigrateSubcmd(migrateCmd),
		newNDASubcmd(ndaCmd),
		newBundlesSubcmd(bundlesPruneCmd),
		newSelfUpdateSubcmd(version),
		newVersionSubcmd(version),
	)

	setGitImpl := func(impl repositories.GitRepository) {
		gitProxy.impl = impl
	}
	return root, setGitImpl
}

// buildNDAStack wires the encrypted forbidden-terms repository plus the
// composite content checker that push.go depends on. The git inspector
// is optional — if `git` is missing from PATH we fall back to a checker
// with no auto-derivation so the rest of aisync still works.
func buildNDAStack(
	encryptionSvc repositories.EncryptionService,
	configRepo repositories.ConfigRepository,
) (repositories.ForbiddenTermsRepository, repositories.NDAContentChecker) {
	forbiddenRepo := infraRepos.NewAgeForbiddenTermsRepository(
		encryptionSvc,
		func(repoPath string) (*entities.Config, error) {
			return configRepo.Load(filepath.Join(repoPath, "config.yaml"))
		},
	)
	gitInspector, err := infraRepos.NewExecGitInspector()
	if err != nil {
		return forbiddenRepo, services.NewCompositeNDAChecker(forbiddenRepo, nil)
	}
	autoDeriver := services.NewAutoDeriver(gitInspector)
	return forbiddenRepo, services.NewCompositeNDAChecker(forbiddenRepo, autoDeriver)
}

func defaultConfigDir() string {
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "aisync")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "aisync")
}

// defaultCacheDir is the per-device storage location for caches that
// must NEVER be committed to the sync repo (auto-derived NDA terms,
// bundle-state.json). Falls back to UserHomeDir-based ~/.cache/aisync
// on every platform; users on Windows still get a home-relative path
// rather than %APPDATA% because the cache is conceptually per-user
// rather than per-roaming-profile. If neither user cache nor home can
// be resolved, it intentionally falls back to the system temp directory
// to avoid returning a relative path.
func defaultCacheDir() string {
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "aisync")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".cache", "aisync")
	}
	return filepath.Join(os.TempDir(), "aisync")
}

// ConfigWantsSystemGit reports whether the config.yaml the command will use
// sets sync.use_system_git. A missing or unreadable config (for example
// before `aisync init`) means no.
func ConfigWantsSystemGit(cmd *cobra.Command) bool {
	config, err := infraRepos.NewYAMLConfigRepository().Load(resolveConfigPath(cmd))
	return err == nil && config.Sync.UseSystemGit
}

func resolveConfigPath(cmd *cobra.Command) string {
	cfgFlag, _ := cmd.Flags().GetString("config")
	if cfgFlag != "" {
		return cfgFlag
	}
	return filepath.Join(resolveRepoPath(cmd), "config.yaml")
}

func resolveRepoPath(cmd *cobra.Command) string {
	repoFlag, _ := cmd.Flags().GetString("repo")
	if repoFlag != "" {
		return repoFlag
	}
	return DefaultRepoPath()
}

// --- Subcommands ---

func newInitSubcmd(initCmd *commands.InitCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "init [github-user]",
		Short: "Initialize a new aifiles repository or clone an existing one",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoPath := resolveRepoPath(cmd)
			refreshScaffolding, _ := cmd.Flags().GetBool("refresh-scaffolding")
			if refreshScaffolding {
				return initCmd.RefreshScaffolding(repoPath)
			}
			remoteURL, _ := cmd.Flags().GetString("remote-url")
			githubUser := ""
			if len(args) > 0 {
				githubUser = args[0]
			}
			keyPath, _ := cmd.Flags().GetString("key")
			return initCmd.Execute(repoPath, githubUser, remoteURL, keyPath, keyKindFlag(cmd))
		},
	}
	cmd.Flags().String("remote-url", "", "full Git URL to clone (overrides github-user shorthand)")
	cmd.Flags().String("key", "", "path to age identity file")
	cmd.Flags().Bool("classic", false, classicFlagUsage+" (a new repo only)")
	cmd.Flags().
		Bool("refresh-scaffolding", false, "overwrite .gitignore, .aisyncignore, and .aisyncencrypt with the latest default templates (existing aifiles repo only)")
	return cmd
}

func newSourceSubcmd(sourceCmd *commands.SourceCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	parent := &cobra.Command{
		Use:   "source",
		Short: "Manage external sources",
	}

	//nolint:exhaustruct // cobra command does not require all fields
	addCmd := &cobra.Command{
		Use:   "add [name]",
		Short: "Add an external source",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fromURL, _ := cmd.Flags().GetString("from-url")

			if fromURL != "" {
				return sourceCmd.AddFromURL(resolveConfigPath(cmd), fromURL)
			}

			if len(args) == 0 {
				return errors.New("name is required when --from-url is not specified")
			}

			repo, _ := cmd.Flags().GetString("source-repo")
			branch, _ := cmd.Flags().GetString("branch")
			ref, _ := cmd.Flags().GetString("ref")
			pathFilter, _ := cmd.Flags().GetString("path")

			var mappings []entities.SourceMapping
			if pathFilter != "" {
				mappings = inferMappingsForPath(pathFilter)
			} else {
				mappings = inferMappings()
			}

			source := entities.Source{
				Name:     args[0],
				Repo:     repo,
				Branch:   branch,
				Ref:      ref,
				Refresh:  "168h",
				Mappings: mappings,
			}
			return sourceCmd.Add(resolveConfigPath(cmd), source)
		},
	}
	addCmd.Flags().String("source-repo", "", "repository in owner/repo format")
	addCmd.Flags().String("branch", "main", "branch to pull from")
	addCmd.Flags().String("ref", "", "pin to a specific tag or SHA")
	addCmd.Flags().String("path", "", "subdirectory within the source repo to restrict mappings")
	addCmd.Flags().String("from-url", "", "import source definition from a remote YAML URL")

	//nolint:exhaustruct // cobra command does not require all fields
	removeCmd := &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove an external source",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return sourceCmd.Remove(resolveConfigPath(cmd), args[0])
		},
	}

	//nolint:exhaustruct // cobra command does not require all fields
	listCmd := &cobra.Command{
		Use:   cmdUseList,
		Short: "List configured external sources",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return sourceCmd.List(resolveConfigPath(cmd))
		},
	}

	//nolint:exhaustruct // cobra command does not require all fields
	updateCmd := &cobra.Command{
		Use:   "update [name]",
		Short: "Re-fetch external sources (ignoring refresh interval)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := ""
			if len(args) > 0 {
				name = args[0]
			}
			return sourceCmd.Update(resolveConfigPath(cmd), resolveRepoPath(cmd), name)
		},
	}

	//nolint:exhaustruct // cobra command does not require all fields
	pinCmd := &cobra.Command{
		Use:   "pin <name>",
		Short: "Pin a source to a specific tag or SHA",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref, _ := cmd.Flags().GetString("ref")
			return sourceCmd.Pin(resolveConfigPath(cmd), args[0], ref)
		},
	}
	pinCmd.Flags().String("ref", "", "tag or SHA to pin to (required)")
	_ = pinCmd.MarkFlagRequired("ref")

	parent.AddCommand(addCmd, removeCmd, listCmd, updateCmd, pinCmd)
	return parent
}

func newPullSubcmd(pullCmd *commands.PullCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Pull shared rules from external sources and apply to AI tool directories",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			force, _ := cmd.Flags().GetBool("force")
			source, _ := cmd.Flags().GetString("source")
			preference, err := preferenceFlag(cmd)
			if err != nil {
				return err
			}
			opts := commands.PullOptions{
				DryRun:       dryRun,
				Force:        force,
				SourceFilter: source,
				Preference:   preference,
			}
			return pullCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd), opts)
		},
	}
	cmd.Flags().Bool("dry-run", false, "preview changes without applying")
	cmd.Flags().String("source", "", "pull only from a specific source")
	addPreferenceFlag(cmd)
	return cmd
}

func newPushSubcmd(pushCmd *commands.PushCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "push",
		Short: "Push personal file changes to the sync repo",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			msg, _ := cmd.Flags().GetString("message")
			skipSecretScan, _ := cmd.Flags().GetBool("skip-secret-scan")
			skipNDAScan, _ := cmd.Flags().GetBool("skip-nda-scan")
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			preference, err := preferenceFlag(cmd)
			if err != nil {
				return err
			}
			return pushCmd.Execute(
				resolveConfigPath(cmd),
				resolveRepoPath(cmd),
				msg,
				commands.PushOptions{
					SkipSecretScan: skipSecretScan,
					SkipNDAScan:    skipNDAScan,
					DryRun:         dryRun,
					Preference:     preference,
				},
			)
		},
	}
	cmd.Flags().StringP("message", "m", "", "custom commit message")
	cmd.Flags().Bool("skip-secret-scan", false, "skip credential regex scanning (not recommended)")
	cmd.Flags().Bool("skip-nda-scan", false, "skip NDA content scanning (strongly discouraged)")
	cmd.Flags().Bool("dry-run", false, "preview what would be sent to the repo without changing anything")
	addPreferenceFlag(cmd)
	return cmd
}

func newSyncSubcmd(syncCmd *commands.SyncCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Pull then push (daily workflow)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			msg, _ := cmd.Flags().GetString("message")
			skipSecretScan, _ := cmd.Flags().GetBool("skip-secret-scan")
			skipNDAScan, _ := cmd.Flags().GetBool("skip-nda-scan")
			preference, err := preferenceFlag(cmd)
			if err != nil {
				return err
			}
			return syncCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd), msg, commands.SyncOptions{
				DryRun:         dryRun,
				Preference:     preference,
				SkipSecretScan: skipSecretScan,
				SkipNDAScan:    skipNDAScan,
			})
		},
	}
	cmd.Flags().Bool("dry-run", false, "preview changes in both directions without applying them")
	cmd.Flags().StringP("message", "m", "", "custom commit message")
	cmd.Flags().Bool("skip-secret-scan", false, "skip credential regex scanning (not recommended)")
	cmd.Flags().Bool("skip-nda-scan", false, "skip NDA content scanning (strongly discouraged)")
	addPreferenceFlag(cmd)
	return cmd
}

// addPreferenceFlag registers --prefer, which resolves personal-file
// conflicts without prompting.
func addPreferenceFlag(cmd *cobra.Command) {
	cmd.Flags().String("prefer", "",
		"resolve conflicts without asking: local, remote, or newer (default: ask; skip when no terminal)")
}

// preferenceFlag parses and validates --prefer.
func preferenceFlag(cmd *cobra.Command) (entities.SyncPreference, error) {
	value, _ := cmd.Flags().GetString("prefer")
	return entities.ParseSyncPreference(value)
}

func newDiffSubcmd(diffCmd *commands.DiffCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Preview what would change on pull",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			source, _ := cmd.Flags().GetString("source")
			personal, _ := cmd.Flags().GetBool("personal")
			shared, _ := cmd.Flags().GetBool("shared")
			summary, _ := cmd.Flags().GetBool("summary")
			reverse, _ := cmd.Flags().GetBool("reverse")
			tool, _ := cmd.Flags().GetString("tool")

			opts := commands.DiffOptions{
				SourceFilter: source,
				Personal:     personal,
				Shared:       shared,
				Summary:      summary,
				Reverse:      reverse,
				Tool:         tool,
			}
			return diffCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd), opts)
		},
	}
	cmd.Flags().String("source", "", "show diff only for a specific source")
	cmd.Flags().Bool("personal", false, "show only personal file changes")
	cmd.Flags().Bool("shared", false, "show only shared file changes")
	cmd.Flags().Bool("summary", false, "show only file names, no content diff")
	cmd.Flags().Bool("reverse", false, "show what remote would look like after push")
	cmd.Flags().String("tool", "", "use an external diff tool")
	return cmd
}

func newWatchSubcmd(watchCmd *commands.WatchCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Monitor file changes in real-time",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			autoPush, _ := cmd.Flags().GetBool("auto-push")
			interval, _ := cmd.Flags().GetString("interval")
			pollingStr, _ := cmd.Flags().GetString("polling-interval")
			debounce := defaultDebounce
			if d, err := time.ParseDuration(interval); err == nil {
				debounce = d
			}
			var pollingInterval time.Duration
			if d, err := time.ParseDuration(pollingStr); err == nil {
				pollingInterval = d
			}
			return watchCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd), autoPush, debounce, pollingInterval)
		},
	}
	cmd.Flags().Bool("auto-push", false, "automatically push after debounce window")
	cmd.Flags().String("interval", "60s", "debounce interval for auto-push")
	cmd.Flags().String("polling-interval", "30s", "polling interval for file change detection (Android/Termux)")
	return cmd
}

func newStatusSubcmd(statusCmd *commands.StatusCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show sync state, managed files, and source freshness",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return statusCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd))
		},
	}
	return cmd
}

func newKeySubcmd(keyCmd *commands.KeyCommand, rekeyCmd *commands.RekeyCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	parent := &cobra.Command{Use: "key", Short: "Manage age encryption keys"}

	//nolint:exhaustruct // cobra command does not require all fields
	parent.AddCommand(
		newKeyGenerateSubcmd(keyCmd),
		&cobra.Command{
			Use:   "import <path>",
			Short: "Import an existing age key",
			Args:  cobra.ExactArgs(1),
			RunE:  func(cmd *cobra.Command, args []string) error { return keyCmd.Import(resolveConfigPath(cmd), args[0]) },
		},
		&cobra.Command{Use: "export", Short: "Export the public key", Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error { return keyCmd.Export(resolveConfigPath(cmd)) }},
		&cobra.Command{Use: "add-recipient <public-key>", Short: "Add an age recipient", Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return keyCmd.AddRecipient(resolveConfigPath(cmd), args[0])
			}},
		&cobra.Command{
			Use:   "import-from-op",
			Short: "Import an age identity from a 1Password item via the op CLI",
			Args:  cobra.NoArgs,
			RunE:  func(cmd *cobra.Command, _ []string) error { return keyCmd.ImportFromOp(resolveConfigPath(cmd)) },
		},
		newKeyRekeySubcmd(rekeyCmd),
	)
	return parent
}

// classicFlagUsage describes --classic, which init and key generate share.
const classicFlagUsage = "make a classic X25519 age key instead of a post-quantum one; " +
	"refused when AGE_PQC_REQUIRED is YES or ALLOW_ONLY_DECRYPT"

// keyKindFlag returns the kind of age key --classic asks for: post-quantum
// unless it is set.
func keyKindFlag(cmd *cobra.Command) entities.KeyKind {
	if classic, _ := cmd.Flags().GetBool("classic"); classic {
		return entities.ClassicKey
	}
	return entities.PostQuantumKey
}

func newKeyGenerateSubcmd(keyCmd *commands.KeyCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate a new age key pair",
		Long: `Generate a new age key pair into the identity file and add its public key to
encryption.recipients. The key is post-quantum (hybrid ML-KEM-768 + X25519,
an "age1pq1..." recipient), the kind age-keygen makes by default since age
v1.4.0, unless --classic asks for a classic X25519 one.

age cannot encrypt one file to both kinds, so a key of the other kind than the
recipients already listed is refused: move the sync repo to post-quantum keys
with "aisync key rekey". AGE_PQC_REQUIRED is honoured as age does: YES and
ALLOW_ONLY_DECRYPT refuse a classic key.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return keyCmd.Generate(resolveConfigPath(cmd), keyKindFlag(cmd))
		},
	}
	cmd.Flags().Bool("classic", false, classicFlagUsage)
	return cmd
}

func newKeyRekeySubcmd(rekeyCmd *commands.RekeyCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use:   "rekey",
		Short: "Re-encrypt the sync repo to a new age key and switch this device to it",
		Long: `Re-encrypt everything in the sync repo from the current age key to a new one:
the personal files, the bundles, the forbidden-terms list and the conversations
on the transcripts branch. Bundles and conversations get the names the new key
gives them, config.yaml lists the new recipients, both branches are pushed, and
this device's identity file is replaced by the new key, the old one kept beside
it as <file>.old-<UTC time>.

The sync repo must have no uncommitted changes other than those of an earlier
re-key to the same key, which a second run finishes. Every other device needs
the new key in its identity file before its next pull.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			newKey, _ := cmd.Flags().GetString("new-key")
			oldKey, _ := cmd.Flags().GetString("old-key")
			recipients, _ := cmd.Flags().GetStringArray("recipient")
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			result, err := rekeyCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd), commands.RekeyOptions{
				NewIdentityPath: newKey,
				OldIdentityPath: oldKey,
				Recipients:      recipients,
				DryRun:          dryRun,
			})
			if err != nil {
				return err
			}
			printRekeyResult(cmd.OutOrStdout(), result, dryRun)
			return nil
		},
	}
	cmd.Flags().String("new-key", "", "identity file of the age key to move the sync repo to")
	cmd.Flags().String("old-key", "",
		"identity file of the key the sync repo is encrypted to now (default: the configured identity)")
	cmd.Flags().StringArray("recipient", nil,
		"recipient to encrypt to, repeatable; replaces the configured recipients (the new key's is always kept)")
	cmd.Flags().Bool("dry-run", false, "pull, then show what would change without changing anything else")
	_ = cmd.MarkFlagRequired("new-key")
	return cmd
}

// printRekeyResult tells the user what the re-key changed, or would change.
func printRekeyResult(out io.Writer, result *commands.RekeyResult, dryRun bool) {
	if result.UpToDate {
		fmt.Fprintf(out, "The sync repo's key and the new key are the same (%s); nothing to do. "+
			"To move from another key, name it with --old-key.\n", result.IdentityPath)
		return
	}
	verb := "Re-encrypted"
	if dryRun {
		verb = "Would re-encrypt"
	}
	fmt.Fprintf(out, "%s %d file(s) and %d conversation(s); %d bundle(s) get new names, "+
		"%d file(s) already used the new key.\n",
		verb, result.Files, result.Conversations, result.Bundles, result.AlreadyNew)
	abbreviated := make([]string, 0, len(result.Recipients))
	for _, recipient := range result.Recipients {
		abbreviated = append(abbreviated, abbreviateRecipient(recipient))
	}
	fmt.Fprintf(out, "Recipients: %s\n", strings.Join(abbreviated, ", "))
	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing was changed.")
		return
	}
	if result.Pushed {
		fmt.Fprintln(out, "Pushed the re-encrypted sync repo.")
	}
	if result.KeptIdentity != "" {
		fmt.Fprintf(out, "This device now uses the new key in %s; the previous one is kept as %s.\n",
			result.IdentityPath, result.KeptIdentity)
	}
	fmt.Fprintln(out, "Install the new key on every other device before its next pull.")
}

// abbreviateRecipient shortens an age recipient for display: a post-quantum
// one is nearly two thousand characters long.
func abbreviateRecipient(recipient string) string {
	const (
		keep     = 12
		ellipsis = "..."
	)
	if len(recipient) <= keep+len(ellipsis)+keep {
		return recipient
	}
	return recipient[:keep] + ellipsis + recipient[len(recipient)-keep:]
}

func newNDASubcmd(ndaCmd *commands.NDACommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	parent := &cobra.Command{
		Use:   "nda",
		Short: "Manage NDA forbidden-terms list and auto-derive exclusions",
	}

	//nolint:exhaustruct // cobra command does not require all fields
	addCmd := &cobra.Command{
		Use:   "add <term>",
		Short: "Add a term to the encrypted forbidden list",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			word, _ := cmd.Flags().GetBool("word")
			regex, _ := cmd.Flags().GetBool("regex")
			mode := commands.AddModeCanonical
			switch {
			case regex:
				mode = commands.AddModeRegex
			case word:
				mode = commands.AddModeWord
			}
			count, added, err := ndaCmd.Add(resolveRepoPath(cmd), args[0], mode)
			if err != nil {
				return err
			}
			if added {
				fmt.Fprintf(cmd.OutOrStdout(), "Added. Forbidden list now has %d term(s).\n", count)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Already present. Forbidden list has %d term(s).\n", count)
			}
			return nil
		},
	}
	addCmd.Flags().Bool("word", false, "match on word boundaries (for short or ambiguous terms)")
	addCmd.Flags().Bool("regex", false, "register a raw Go regex pattern")

	//nolint:exhaustruct // cobra command does not require all fields
	removeCmd := &cobra.Command{
		Use:   "remove <term>",
		Short: "Remove a term from the encrypted forbidden list",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			count, removed, err := ndaCmd.Remove(resolveRepoPath(cmd), args[0])
			if err != nil {
				return err
			}
			if removed {
				fmt.Fprintf(cmd.OutOrStdout(), "Removed. Forbidden list now has %d term(s).\n", count)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Not found. Forbidden list has %d term(s).\n", count)
			}
			return nil
		},
	}

	listCmd := newNDAListSubcmd(ndaCmd)
	listCmd.Flags().Bool("show", false,
		"print the full explicit list (default hides it so terminal scrollback cannot leak terms)")

	//nolint:exhaustruct // cobra command does not require all fields
	ignoreCmd := &cobra.Command{
		Use:   "ignore <term>",
		Short: "Exclude a term from auto-derivation (adds to config.yaml:nda.auto_derive_exclude)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return ndaCmd.Ignore(resolveRepoPath(cmd), args[0])
		},
	}

	parent.AddCommand(addCmd, removeCmd, listCmd, ignoreCmd)
	return parent
}

// newNDAListSubcmd builds the `aisync nda list` subcommand. Extracted
// from [newNDASubcmd] so the parent stays under the gocognit threshold;
// the cosmetic `disabled in config` branch makes the inline definition
// too cyclomatic to keep nested.
func newNDAListSubcmd(ndaCmd *commands.NDACommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	return &cobra.Command{
		Use:   cmdUseList,
		Short: "Show the current forbidden-terms summary",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			show, _ := cmd.Flags().GetBool("show")
			summary, err := ndaCmd.List(resolveRepoPath(cmd), show)
			if err != nil {
				return err
			}
			printNDASummary(cmd, summary)
			return nil
		},
	}
}

// printNDASummary formats the `aisync nda list` summary line and the
// optional explicit-term list. Distinguishes "0 active because
// nda.heuristics is false" from "the binary defines no heuristics" so a
// user reading "0" doesn't assume the wrong thing.
func printNDASummary(cmd *cobra.Command, summary commands.ListSummary) {
	heuristicTotal := services.HeuristicCount()
	if summary.Heuristics == 0 && heuristicTotal > 0 {
		fmt.Fprintf(
			cmd.OutOrStdout(),
			"Explicit: %d term(s)  |  Compile-time heuristics: %d available, disabled in config  (auto-derive count is per-push)\n",
			summary.Explicit,
			heuristicTotal,
		)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(),
			"Explicit: %d term(s)  |  Compile-time heuristics: %d  (auto-derive count is per-push)\n",
			summary.Explicit, summary.Heuristics,
		)
	}
	if len(summary.ExplicitAll) > 0 {
		fmt.Fprintln(cmd.OutOrStdout())
		for _, t := range summary.ExplicitAll {
			fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", t.Original)
		}
	}
}

func newDeviceSubcmd(deviceCmd *commands.DeviceCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	parent := &cobra.Command{Use: "device", Short: "Manage registered devices"}

	//nolint:exhaustruct // cobra command does not require all fields
	parent.AddCommand(
		&cobra.Command{Use: cmdUseList, Short: "List registered devices", Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error { return deviceCmd.List(resolveRepoPath(cmd)) }},
		&cobra.Command{Use: "rename <old> <new>", Short: "Rename a device", Args: cobra.ExactArgs(deviceRenameArgs),
			RunE: func(cmd *cobra.Command, args []string) error {
				return deviceCmd.Rename(resolveRepoPath(cmd), args[0], args[1])
			}},
		&cobra.Command{Use: "remove <name>", Short: "Remove a device", Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return deviceCmd.Remove(resolveRepoPath(cmd), args[0])
			}},
	)
	return parent
}

func newDoctorSubcmd(doctorCmd *commands.DoctorCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	return &cobra.Command{
		Use: "doctor", Short: "Diagnose common issues", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return doctorCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd))
		},
	}
}

func newMigrateSubcmd(migrateCmd *commands.MigrateCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use: "migrate", Short: "Migrate from legacy setups", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			return migrateCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd), dryRun)
		},
	}
	cmd.Flags().Bool("dry-run", false, "preview migration without modifying files")
	return cmd
}

// newBundlesSubcmd builds the `aisync bundles` parent command and its
// `prune` child. Future subcommands (e.g. `bundles list`) hang off the
// same parent without re-wiring the controllers root.
func newBundlesSubcmd(pruneCmd *commands.PruneBundlesCommand) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	parent := &cobra.Command{
		Use:   "bundles",
		Short: "Manage opaque project bundles synced for tools that have BundleSpecs",
	}

	//nolint:exhaustruct // cobra command does not require all fields
	prune := &cobra.Command{
		Use:   "prune",
		Short: "Remove bundles from the sync repo whose source dir no longer exists",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := pruneCmd.Execute(resolveConfigPath(cmd), resolveRepoPath(cmd))
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(),
				"Scanned %d bundle(s); removed %d.\n", result.Scanned, result.Removed)
			return nil
		},
	}

	parent.AddCommand(prune)
	return parent
}

func newSelfUpdateSubcmd(version string) *cobra.Command {
	updateCmd := selfupdate.NewCommand(RepoOwner, RepoName, BinaryName, version).
		WithAttestation(selfUpdateAttestation())
	//nolint:exhaustruct // cobra command does not require all fields
	cmd := &cobra.Command{
		Use: "self-update", Short: "Update aisync to the latest version", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			force, _ := cmd.Flags().GetBool("force")
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			return updateCmd.Execute(dryRun, force)
		},
	}
	// `--force` is inherited from the root persistent flags; register `--dry-run` here
	// so `self-update --dry-run` is accepted instead of failing with "unknown flag".
	cmd.Flags().Bool("dry-run", false, "Show what would be updated without performing it")
	return cmd
}

func newVersionSubcmd(version string) *cobra.Command {
	//nolint:exhaustruct // cobra command does not require all fields
	return &cobra.Command{
		Use: "version", Short: "Print aisync version", Args: cobra.NoArgs,
		Run: func(_ *cobra.Command, _ []string) { fmt.Fprintln(os.Stdout, "aisync "+version) },
	}
}

// inferMappingsForPath generates a single source mapping for a specific
// subdirectory within the source repo.
func inferMappingsForPath(subpath string) []entities.SourceMapping {
	return []entities.SourceMapping{
		{Source: subpath, Target: "shared/" + subpath},
	}
}

// inferMappings generates default source mappings for common directory structures.
func inferMappings() []entities.SourceMapping {
	return []entities.SourceMapping{
		{Source: "claude/rules", Target: "shared/claude/rules"},
		{Source: "claude/commands", Target: "shared/claude/commands"},
		{Source: "claude/agents", Target: "shared/claude/agents"},
		{Source: "claude/hooks", Target: "shared/claude/hooks"},
		{Source: "claude/skills", Target: "shared/claude/skills"},
		{Source: "cursor/rules", Target: "shared/cursor/rules"},
		{Source: "cursor/skills", Target: "shared/cursor/skills"},
		{Source: "copilot/instructions", Target: "shared/copilot/instructions"},
		{Source: "codex/rules", Target: "shared/codex/rules"},
	}
}
