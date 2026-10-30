package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"company-brain/cli/internal/auth"
	"company-brain/cli/internal/config"
	"company-brain/cli/internal/oauthlogin"
	sdk "github.com/Brainers-Labs/breno/packages/sdk-go/client"
	"github.com/Brainers-Labs/breno/packages/sdk-go/models"

	"github.com/spf13/cobra"
)

/* ---------------------------------------------------- token resolution */

// resolveSDKToken resolves the personal access token (sirmx_mcp_*) the
// public REST API requires, in this order: --token flag, BRENO_MCP_TOKEN,
// the OAuth sign-in credential stored by 'breno login'. An expired
// refreshable credential is refreshed once against the issuer's token
// endpoint before the command runs; a refresh failure is reported, not
// papered over.
func resolveSDKToken(flagToken string) (string, error) {
	token := firstNonEmpty(flagToken, os.Getenv("BRENO_MCP_TOKEN"))
	if token != "" {
		if !strings.HasPrefix(token, "sirmx_mcp_") {
			return "", fmt.Errorf("that token is not a personal access token (they start with sirmx_mcp_); sign in with 'breno login' or create one in Connect AI")
		}
		return token, nil
	}

	cfgManager := globalCtx.Config.(*config.Manager)
	store := auth.NewStore(cfgManager.ConfigDir())
	cred, err := store.GetOAuthToken(globalCtx.ProfileName)
	if err != nil || cred.AccessToken == "" {
		return "", fmt.Errorf("no personal access token available: sign in with 'breno login', pass --token, or set BRENO_MCP_TOKEN")
	}

	if cred.ExpiresAt.IsZero() || time.Until(cred.ExpiresAt) > time.Minute || cred.RefreshToken == "" {
		return cred.AccessToken, nil
	}

	// The access token is expired (or about to be): refresh it for real.
	refreshed, err := oauthlogin.Refresh(cmdCtx(), &http.Client{Timeout: 30 * time.Second},
		globalCtx.Client.GetBaseURL(), cred.ClientID, cred.RefreshToken, "")
	if err != nil {
		return "", fmt.Errorf("sign-in expired and the refresh failed; run 'breno login' again (%v)", err)
	}
	if refreshed.RefreshToken != "" {
		cred.RefreshToken = refreshed.RefreshToken
	}
	cred.AccessToken = refreshed.AccessToken
	cred.ExpiresAt = time.Now().Add(time.Duration(refreshed.ExpiresIn) * time.Second)
	cred.Scope = refreshed.Scope
	if err := store.SaveOAuthToken(globalCtx.ProfileName, cred); err != nil {
		return "", fmt.Errorf("refreshed the token but could not save it: %v", err)
	}
	return cred.AccessToken, nil
}

func cmdCtx() context.Context {
	if ctx := rootCmd.Context(); ctx != nil {
		return ctx
	}
	return context.Background()
}

func newSDK(token string) *sdk.Client {
	return sdk.NewClient(sdk.Config{
		BaseURL:   globalCtx.Client.GetBaseURL(),
		Token:     token,
		UserAgent: "breno-cli/" + Version,
	})
}

// sdkRun resolves the token, runs fn, renders the result once and stops
// cobra from re-printing what the renderer already showed.
func sdkRun(fn func(ctx context.Context, c *sdk.Client) (interface{}, error)) error {
	token, err := resolveSDKToken("")
	if err != nil {
		fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", err)
		return errSilent
	}
	data, callErr := fn(cmdCtx(), newSDK(token))
	if callErr != nil {
		fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", callErr)
		return errSilent
	}
	renderOrPrint(data)
	return nil
}

// renderOrPrint sends data through the configured renderer for machine
// modes, or prints a dedicated human view in table/pretty modes.
func renderOrPrint(data interface{}) {
	switch fmtStr := globalCtx.Renderer.Format(); fmtStr {
	case "json", "yaml", "csv":
		globalCtx.Renderer.Render(data, nil)
	default:
		switch v := data.(type) {
		case *models.Answer:
			(askView{v}).print(globalCtx.Stdout)
		case []models.SearchResult:
			(searchView{v}).print(globalCtx.Stdout)
		case *models.UploadResult:
			printCaptureOutcome(globalCtx.Stdout, v.ID, v.Status, v.JobID, v.Duplicate)
		case *models.CaptureResult:
			printCaptureOutcome(globalCtx.Stdout, v.DocumentID, v.Status, v.JobID, v.Duplicate)
		default:
			fmt.Fprintf(globalCtx.Stdout, "%v\n", data)
		}
	}
}

func printCaptureOutcome(w io.Writer, id, status, jobID string, duplicate bool) {
	if duplicate {
		fmt.Fprintf(w, "Saved before — identical content; the existing item %s (status %s) is returned unchanged.\n", id, status)
		return
	}
	if jobID != "" {
		fmt.Fprintf(w, "Accepted %s (job %s, status %s). Processing continues in the background; check it in your knowledge list.\n", id, jobID, status)
		return
	}
	fmt.Fprintf(w, "Saved %s (status %s).\n", id, status)
}

/* --------------------------------------------------------------- ask */

var askCmd = &cobra.Command{
	Use:   "ask <question>",
	Short: "Ask Breno a question (grounded answer with citations; may spend workspace credits)",
	Long: `Asks a question against your workspace's knowledge and prints the grounded
answer with its citations. This is the same engine ask_knowledge serves; the
answer is composed by Breno and consumes credits depending on your plan.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		sourcesFlag, _ := cmd.Flags().GetString("sources")
		documentIDFlag, _ := cmd.Flags().GetString("document-id")
		conversationFlag, _ := cmd.Flags().GetString("conversation")
		in := models.AskRequest{
			Question:       strings.Join(args, " "),
			Sources:        sourcesFlag,
			DocumentID:     documentIDFlag,
			ConversationID: conversationFlag,
		}
		return sdkRun(func(ctx context.Context, c *sdk.Client) (interface{}, error) {
			return c.Ask(ctx, in)
		})
	},
}

/* ------------------------------------------------------------- search */

var searchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search your workspace's knowledge (no answer generated, no credits spent)",
	Long: `Searches documents, notes, links, meetings and synced sources with hybrid
keyword + semantic retrieval, best matches first. Nothing is generated and no
credits are spent.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		modeFlag, _ := cmd.Flags().GetString("mode")
		return sdkRun(func(ctx context.Context, c *sdk.Client) (interface{}, error) {
			return c.Search(ctx, strings.Join(args, " "), modeFlag)
		})
	},
}

/* ------------------------------------------------------------ capture */

var captureCmd = &cobra.Command{
	Use:   "capture",
	Short: "Capture a note or a URL into your workspace's knowledge",
}

var captureNoteCmd = &cobra.Command{
	Use:   "note --title <title> [--content <markdown>]",
	Short: "Save a Markdown note directly (REST: this is you, a human, saving — not an AI proposal)",
	Long: `Saves a note into the workspace's knowledge through the public REST capture
endpoint. This is the human path: it saves directly.

The MCP round-trip is different by design: an AI assistant must propose first
(capture_note → show → you approve → capture_confirm). This command is you, so
no proposal step applies. Content comes from --content or stdin.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		title, _ := cmd.Flags().GetString("title")
		content, _ := cmd.Flags().GetString("content")
		visibility, _ := cmd.Flags().GetString("visibility")
		if title == "" {
			err := fmt.Errorf("--title is required")
			fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", err)
			return errSilent
		}
		if content == "" {
			raw, err := io.ReadAll(globalCtx.Stdin)
			if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
				noContent := fmt.Errorf("no note content: pass --content or pipe the note text on stdin")
				fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", noContent)
				return errSilent
			}
			content = string(raw)
		}
		return sdkRun(func(ctx context.Context, c *sdk.Client) (interface{}, error) {
			return c.CaptureNote(ctx, title, content, visibility)
		})
	},
}

var captureURLCmd = &cobra.Command{
	Use:   "url <url>",
	Short: "Save a web page, video or file link; Breno reads it in the background",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		depthFlag, _ := cmd.Flags().GetString("depth")
		tagsFlag, _ := cmd.Flags().GetString("tags")
		visibilityFlag, _ := cmd.Flags().GetString("visibility")
		in := models.CaptureRequest{
			URL:        args[0],
			Depth:      depthFlag,
			Tags:       splitCSV(tagsFlag),
			Visibility: visibilityFlag,
		}
		return sdkRun(func(ctx context.Context, c *sdk.Client) (interface{}, error) {
			return c.CaptureURL(ctx, in)
		})
	},
}

/* ------------------------------------------------------------- export */

var exportCmd = &cobra.Command{
	Use:   "export [--ids id1,id2] [--out file]",
	Short: "Export what you can read as a portable bundle (JSON or .zip)",
	Long: `Exports knowledge in the portable v2 bundle format. With --out, writes a file
(a real zip when the name ends in .zip, otherwise the bundle JSON); without it,
the bundle JSON goes to stdout. Small selected exports are returned inline; a
too-large archive returns an export job to poll — the command says so plainly
when that happens.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		idsFlag, _ := cmd.Flags().GetString("ids")
		outFlag, _ := cmd.Flags().GetString("out")
		ids := splitCSV(idsFlag)

		token, err := resolveSDKToken("")
		if err != nil {
			fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", err)
			return errSilent
		}
		c := newSDK(token)
		ctx := cmdCtx()

		if outFlag == "" {
			return sdkRun(func(ctx context.Context, c *sdk.Client) (interface{}, error) {
				return c.Export(ctx, ids...)
			})
		}

		if strings.HasSuffix(strings.ToLower(outFlag), ".zip") {
			f, ferr := os.Create(outFlag)
			if ferr != nil {
				fmt.Fprintf(globalCtx.Stderr, "Error: could not create %s: %v\n", outFlag, ferr)
				return errSilent
			}
			_, werr := c.ExportZip(ctx, f, ids...)
			_ = f.Close()
			if werr != nil {
				fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", werr)
				return errSilent
			}
			if st, serr := os.Stat(outFlag); serr == nil {
				fmt.Fprintf(globalCtx.Stdout, "Exported %s (zip archive, %d bytes).\n", outFlag, st.Size())
			} else {
				fmt.Fprintf(globalCtx.Stdout, "Exported %s (zip archive).\n", outFlag)
			}
			return nil
		}

		bundle, berr := c.Export(ctx, ids...)
		if berr != nil {
			fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", berr)
			return errSilent
		}
		raw, jerr := json.MarshalIndent(bundle, "", "  ")
		if jerr == nil {
			werr := os.WriteFile(outFlag, raw, 0644)
			if werr != nil {
				berr = werr
			}
		}
		if berr != nil {
			fmt.Fprintf(globalCtx.Stderr, "Error: %v\n", berr)
			return errSilent
		}
		fmt.Fprintf(globalCtx.Stdout, "Exported %s (bundle JSON, %d bytes, %d items).\n", outFlag, len(raw), len(bundle.Documents))
		return nil
	},
}

/* ------------------------------------------------------------ helpers */

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// errSilent stops cobra from repeating an error the command already
// printed; it still makes the process exit non-zero.
var errSilent = errSilentErr{}

type errSilentErr struct{}

func (errSilentErr) Error() string { return "command failed" }

func init() {
	askCmd.Flags().String("sources", "", "sources: knowledge (default), web, both")
	askCmd.Flags().String("document-id", "", "ask against one specific item")
	askCmd.Flags().String("conversation", "", "conversation id to continue an earlier ask")
	searchCmd.Flags().String("mode", "", "retrieval mode (the engine picks a sensible default when omitted)")
	rootCmd.AddCommand(askCmd)
	rootCmd.AddCommand(searchCmd)

	captureNoteCmd.Flags().String("title", "", "note title (required)")
	captureNoteCmd.Flags().String("content", "", "note content (Markdown); omitted = read stdin")
	captureNoteCmd.Flags().String("visibility", "workspace", "workspace-wide (workspace) or private")
	captureURLCmd.Flags().String("depth", "", "reading depth: concise | detailed | full-notes")
	captureURLCmd.Flags().String("tags", "", "comma-separated tags")
	captureURLCmd.Flags().String("visibility", "", "workspace | private")
	captureCmd.AddCommand(captureNoteCmd)
	captureCmd.AddCommand(captureURLCmd)
	rootCmd.AddCommand(captureCmd)

	exportCmd.Flags().String("ids", "", "comma-separated item ids; empty = everything readable")
	exportCmd.Flags().String("out", "", "write to this file (.zip for a real zip archive; without it the JSON bundle goes to stdout)")
	rootCmd.AddCommand(exportCmd)
}

/* --------------------------------------------------------- human views */

// askView prints an answer for human output modes: the answer text, the
// confidence and the citations, with the insufficient-evidence warning
// shown honestly when the engine reports it.
type askView struct{ a *models.Answer }

func (v askView) print(w io.Writer) {
	a := v.a
	fmt.Fprintln(w, strings.TrimSpace(a.Answer))
	fmt.Fprintf(w, "\nConfidence: %.0f%%\n", a.Confidence*100)
	if a.InsufficientEvidence {
		fmt.Fprintln(w, "Note: the engine flagged insufficient evidence — treat the answer with suspicion or narrow the question.")
	}
	if len(a.Evidence) > 0 {
		fmt.Fprintln(w, "\nCitations:")
		for i, e := range a.Evidence {
			title := e.Title
			if title == "" {
				title = "(untitled)"
			}
			fmt.Fprintf(w, "  [%d] %s — %s\n", i+1, title, e.URL)
		}
	}
}

// searchView prints search results as a plain aligned list for human
// output modes.
type searchView struct{ results []models.SearchResult }

func (v searchView) print(w io.Writer) {
	if len(v.results) == 0 {
		fmt.Fprintln(w, "No results.")
		return
	}
	for _, r := range v.results {
		title := r.Title
		if title == "" {
			title = "(untitled)"
		}
		fmt.Fprintf(w, "%s  %s\n", pad(title, 40), r.URL)
		fmt.Fprintf(w, "    score %.3f  item %s\n", r.FinalScore, r.DocumentID)
		passage := strings.Join(strings.Fields(r.Text), " ")
		if len(passage) > 160 {
			passage = passage[:159] + " …"
		}
		if passage != "" {
			fmt.Fprintf(w, "    %s\n", passage)
		}
		fmt.Fprintln(w)
	}
}

func pad(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}
