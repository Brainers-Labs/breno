package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
	Use:   "completion <bash|zsh|fish|powershell>",
	Short: "Generate shell autocomplete scripts",
	Long: `To load completions:

Bash:

  $ source <(brainers completion bash)

  # To load completions for each session, add to ~/.bashrc:
  $ brainers completion bash > /etc/bash_completion.d/brainers

Zsh:

  # If shell completion is not already enabled in your environment,
  # you will need to enable it. You can execute the following once:
  $ echo "autoload -U compinit; compinit" >> ~/.zshrc

  # To load completions for each session, run:
  $ brainers completion zsh > "${fpath[1]}/_brainers"

Fish:

  $ brainers completion fish > ~/.config/fish/completions/brainers.fish

PowerShell:

  PS> brainers completion powershell | Out-String | Invoke-Expression
`,
	Args:      cobra.ExactArgs(1),
	ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
	Run: func(cmd *cobra.Command, args []string) {
		globalCtx.Logger.Println("Running completion command for " + args[0])
		
		switch args[0] {
		case "bash":
			_ = rootCmd.GenBashCompletion(os.Stdout)
		case "zsh":
			_ = rootCmd.GenZshCompletion(os.Stdout)
		case "fish":
			_ = rootCmd.GenFishCompletion(os.Stdout, true)
		case "powershell":
			_ = rootCmd.GenPowerShellCompletion(os.Stdout)
		}
	},
}

func init() {
	rootCmd.AddCommand(completionCmd)
}
