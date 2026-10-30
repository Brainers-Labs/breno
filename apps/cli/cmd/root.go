package cmd

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"company-brain/cli/internal/auth"
	"company-brain/cli/internal/client"
	"company-brain/cli/internal/config"
	"company-brain/cli/internal/context"
	"company-brain/cli/internal/output"
	"github.com/spf13/cobra"
)

var (
	cfgFile     string
	profileName string
	outputFlag  string
	globalCtx   *context.Context
	rootCmd     = &cobra.Command{
		Use:   "breno",
		Short: "Breno CLI — organizational memory, from your terminal",
		Long:  `The CLI control console for Breno, the organizational memory layer: read, ask, export, capture and serve MCP from your terminal.`,
		// Commands print their own errors (renderer or fmt) so failures show
		// exactly once; cobra would otherwise re-print the same text.
		SilenceErrors: true,
		SilenceUsage:  true,
	}
)

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initCLIContext)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file path (default is $HOME/.breno/config.yaml)")
	rootCmd.PersistentFlags().StringVarP(&profileName, "profile", "p", "", "configuration profile to use")
	rootCmd.PersistentFlags().StringVarP(&outputFlag, "output", "o", "", "output format (table, json, yaml, csv, raw, pretty)")
}

func initCLIContext() {
	// Initialize context configuration
	cfgManager, err := config.NewManager(cfgFile)
	if err != nil {
		log.Fatalf("Error initializing configuration manager: %v", err)
	}

	fileCfg, err := cfgManager.Load()
	if err != nil {
		log.Fatalf("Error loading config: %v", err)
	}

	// Select active profile
	activeProfile := fileCfg.DefaultProfile
	if profileName != "" {
		activeProfile = profileName
	}
	if activeProfile == "" {
		activeProfile = "local"
	}

	profile, ok := fileCfg.Profiles[activeProfile]
	if !ok {
		// Fallback defaults
		profile = config.Profile{
			APIURL:       "http://localhost:8080/api/v1",
			Organization: "default-org",
			Auth:         "keychain",
			Output:       "table",
		}
	}

	// Override output mode if flag set
	selectedOutput := profile.Output
	if outputFlag != "" {
		selectedOutput = outputFlag
	}

	// Setup logging to ~/.breno/logs/YYYY-MM-DD.log
	logDir := filepath.Join(cfgManager.ConfigDir(), "logs")
	_ = os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, time.Now().Format("2006-01-02")+".log")
	logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)

	var logWriter io.Writer = logFile
	if logFile == nil {
		logWriter = io.Discard
	}
	logger := log.New(logWriter, "[breno] ", log.LstdFlags)

	// Load stored token
	authStore := auth.NewStore(cfgManager.ConfigDir())
	token, _ := authStore.GetToken(activeProfile)

	// Create API client
	apiClient := client.NewClient(profile.APIURL, token)

	// Setup Output Renderer
	renderer := output.NewRenderer(os.Stdout, os.Stderr, selectedOutput)

	globalCtx = &context.Context{
		Config:      cfgManager,
		Client:      apiClient,
		Renderer:    renderer,
		Logger:      logger,
		ProfileName: activeProfile,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Stdin:       os.Stdin,
	}
}

func GetRootCmd() *cobra.Command {
	return rootCmd
}
