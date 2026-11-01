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
			// /releases/latest ignores pre-releases, so a repo whose only
			// releases are pre-releases answers 404 here. That is not the
			// same thing as "no releases": look once at the plain list and
			// say which it is.
			reqList, _ := http.NewRequestWithContext(cmdCtx(), http.MethodGet, githubAPIBase+"/repos/"+githubRepo+"/releases?per_page=1", nil)
			reqList.Header.Set("Accept", "application/vnd.github+json")
			respList, errList := client.Do(reqList)
			if errList != nil {
				return printErrf("could not reach GitHub: %v", errList)
			}
			defer respList.Body.Close()
			rawList, _ := io.ReadAll(io.LimitReader(respList.Body, 1<<20))
			if respList.StatusCode != http.StatusOK {
				if respList.StatusCode == http.StatusNotFound {
					return printErrf("GitHub returned 404: no public releases are visible for %s — a private repository hides its releases from update; make the repository public to use update", githubRepo)
				}
				return printErrf("GitHub returned %d: %s", respList.StatusCode, strings.TrimSpace(string(rawList)))
			}
			var listed []struct {
				TagName    string `json:"tag_name"`
				HTMLURL    string `json:"html_url"`
				Prerelease bool   `json:"prerelease"`
			}
			if err := json.Unmarshal(rawList, &listed); err != nil {
				return printErrf("GitHub's response was not a release list")
			}
			if len(listed) == 0 {
				fmt.Fprintln(globalCtx.Stdout, "No releases have been published yet, so there is nothing to update.")
				return nil
			}
			only := listed[0]
			if only.Prerelease {
				fmt.Fprintf(globalCtx.Stdout, "Installed: %s\nNo stable release is published; the newest release is a pre-release (%s):\n%s\n",
					Version, only.TagName, only.HTMLURL)
				return nil
			}
			fmt.Fprintf(globalCtx.Stdout, "Installed: %s\nThe newest release is %s:\n%s\n", Version, only.TagName, only.HTMLURL)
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
