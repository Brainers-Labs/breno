# github.com/Brainers-Labs/breno/packages/sdk-go

Go client for Breno's public REST API: read, search, ask, export and add
knowledge with a personal access token (Settings → Connect AI). See
`docs/api/README.md` for scopes, rate limits and errors.

Install after the first tagged release of this repo:
`go get github.com/Brainers-Labs/breno/packages/sdk-go@latest`. Until then,
clone this repository and add a `replace` directive:

```go
// go.mod:
// require github.com/Brainers-Labs/breno/packages/sdk-go v0.0.0
// replace github.com/Brainers-Labs/breno/packages/sdk-go => ../packages/sdk-go

```go
import (
	"github.com/Brainers-Labs/breno/packages/sdk-go/client"
	apierrors "github.com/Brainers-Labs/breno/packages/sdk-go/errors"
	"github.com/Brainers-Labs/breno/packages/sdk-go/models"
)

c := client.NewClient(client.Config{
	BaseURL: "https://breno.example.com", // or …/api/v1
	Token:   os.Getenv("BRENO_TOKEN"),    // sirmx_mcp_…
})
```

## Read (scope `read`)

```go
page, err := c.ListDocuments(ctx, client.ListOptions{SourceType: "note", Owner: "me", Limit: 50})
if page.HasMore() {
	next, _ := c.ListDocuments(ctx, page.Next())
	_ = next
}

it := c.Documents(client.ListOptions{UpdatedSince: time.Now().AddDate(0, 0, -7)})
for it.Next(ctx) {
	d := it.Document()
	fmt.Println(d.Title, d.Sensitivity)
}
if err := it.Err(); err != nil { … }

cards, _ := c.ListDocumentCards(ctx, client.ListOptions{Tag: "customers"})
doc, _ := c.GetDocument(ctx, id)
text, _ := c.GetText(ctx, id)        // any item's full text
note, _ := c.GetContent(ctx, noteID) // notes only
hits, _ := c.Search(ctx, "data retention policy", "")
sources, _ := c.ListSources(ctx)     // connectors + connections with sync status
```

## Ask (scope `ask`)

```go
a, err := c.Ask(ctx, models.AskRequest{Question: "What did we decide about Q3?"})
for _, cite := range a.Evidence {
	if cite.Source != nil {
		fmt.Println(cite.Source.URL)
	}
}

s, err := c.AskStream(ctx, models.AskRequest{Question: "Summarise last week"})
defer s.Close()
for s.Next() {
	if ev := s.Event(); ev.Type == "chunk" {
		fmt.Print(ev.Text)
	}
}
```

## Export (scope `export`)

```go
bundle, err := c.Export(ctx)            // everything readable, or c.Export(ctx, id1, id2)
f, _ := os.Create("breno-export.zip")
_, err = c.ExportZip(ctx, f)
```

## Write (scope `write`)

```go
f, _ := os.Open("report.pdf")
up, err := c.UploadFile(ctx, "report.pdf", f, client.UploadOptions{Visibility: "private"})
cap, err := c.CaptureURL(ctx, models.CaptureRequest{URL: "https://example.com/post"})
n, err := c.CaptureNote(ctx, "Standup 8 Oct", "- shipped the API", "")
_, err = c.UpdateNote(ctx, n.ID, models.ContentUpdate{PlainText: "- shipped the API\n- docs"}) // your own notes only
```

## Errors

Non-2xx responses return `*errors.APIError` (`Status`, `Code`, `Message`,
`Details`, `RetryAfter`). Helpers: `IsUnauthorized`, `IsForbidden`,
`IsInsufficientScope`, `IsNotFound`, `IsRateLimited`.

```go
if apierrors.IsRateLimited(err) {
	e, _ := apierrors.As(err)
	time.Sleep(e.RetryAfter)
}
```

## Development

`go test ./...` runs every method against an `httptest` server, and
`models/models_spec_test.go` checks each model's JSON fields against the
schemas in `docs/openapi.yaml`.
