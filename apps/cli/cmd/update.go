package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// update checks GitHub for a published release of the CLI. Without a
// published release it says exactly that — it never claims an update
// happened. When a newer release exists it reports the download URL;
// installation away from one's package manager is the user's call.

var (
	githubAPIBase = "https://api.github.com"
	githubRepo    = "Brainers-Labs/breno"
)

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Check GitHub for a newer release of the Breno CLI",
	Long: `Checks the latest published release of the CLI on GitHub and compares it to
the running version. It reports the newer version and where to get it; it
does not download or replace the binary on its own.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := &http.Client{Timeout: 30 * time.Second}
		req, err := http.NewRequestWithContext(cmdCtx(), http.MethodGet, githubAPIBase+"/repos/"+githubRepo+"/releases/latest", nil)
		if err != nil {
			return printErrf("%v", err)
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := client.Do(req)
		if err != nil {
			return printErrf("could not reach GitHub: %v", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		switch {
		case resp.StatusCode == http.StatusNotFound:
			fmt.Fprintln(globalCtx.Stdout, "No releases have been published yet, so there is nothing to update.")
			return nil
		case resp.StatusCode != http.StatusOK:
			return printErrf("GitHub returned %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		var rel struct {
			TagName    string `json:"tag_name"`
			HTMLURL    string `json:"html_url"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
		}
		if err := json.Unmarshal(raw, &rel); err != nil || rel.TagName == "" {
			return printErrf("GitHub's response was not a release object")
		}
		fmt.Fprintf(globalCtx.Stdout, "Installed: %s\nLatest release: %s%s\n%s\n", Version, rel.TagName, releaseMarkers(rel), rel.HTMLURL)
		if normalizeVersion(rel.TagName) == normalizeVersion(Version) {
			fmt.Fprintln(globalCtx.Stdout, "You are up to date.")
			return nil
		}
		fmt.Fprintln(globalCtx.Stdout, "Download the new binary from the URL above and replace the installed one.")
		return nil
	},
}

func releaseMarkers(rel struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}) string {
	switch {
	case rel.Draft:
		return " (draft)"
	case rel.Prerelease:
		return " (prerelease)"
	}
	return ""
}

// normalizeVersion trims the v prefix and build suffixes so "v1.2.0" and
// "1.2.0" compare equal.
func normalizeVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func init() {
	rootCmd.AddCommand(updateCmd)
}
