package normalization

import (
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/connector/domain"
)

// Normalizer converts canonical connector objects into DocumentSource-compatible acquisition requests.
// This is the bridge between the connector framework and the existing ingestion pipeline.
type Normalizer struct{}

// NewNormalizer creates a new normalizer instance.
func NewNormalizer() *Normalizer {
	return &Normalizer{}
}

// DocumentToSource converts a canonical document into an ingestion AcquisitionRequest.
func (n *Normalizer) DocumentToSource(orgID string, doc *domain.CanonicalDocument, providerName string) *sources.AcquisitionRequest {
	return &sources.AcquisitionRequest{
		OrgID:       orgID,
		Filename:    sanitizeFilename(doc.Title),
		ContentType: resolveContentType(doc.ContentType),
		Size:        doc.Size,
		Source:      providerName,
		Reader:      strings.NewReader(doc.Content),
	}
}

// MessageToSource converts a canonical message into an ingestion AcquisitionRequest.
func (n *Normalizer) MessageToSource(orgID string, msg *domain.CanonicalMessage, providerName string) *sources.AcquisitionRequest {
	content := fmt.Sprintf("[%s] %s: %s", msg.Timestamp.Format(time.RFC3339), msg.AuthorName, msg.Content)
	filename := fmt.Sprintf("message_%s.txt", msg.ExternalID)
	return &sources.AcquisitionRequest{
		OrgID:       orgID,
		Filename:    filename,
		ContentType: "text/plain",
		Size:        int64(len(content)),
		Source:      providerName,
		Reader:      strings.NewReader(content),
	}
}

// WikiPageToSource converts a canonical wiki page into an ingestion AcquisitionRequest.
func (n *Normalizer) WikiPageToSource(orgID string, page *domain.CanonicalWikiPage, providerName string) *sources.AcquisitionRequest {
	content := fmt.Sprintf("# %s\n\n%s", page.Title, page.Content)
	return &sources.AcquisitionRequest{
		OrgID:       orgID,
		Filename:    sanitizeFilename(page.Title) + ".md",
		ContentType: "text/markdown",
		Size:        int64(len(content)),
		Source:      providerName,
		Reader:      strings.NewReader(content),
	}
}

// IssueToSource converts a canonical project issue into an ingestion AcquisitionRequest.
func (n *Normalizer) IssueToSource(orgID string, issue *domain.CanonicalIssue, providerName string) *sources.AcquisitionRequest {
	content := fmt.Sprintf("# %s\n\nStatus: %s\nPriority: %s\n\n%s",
		issue.Title, issue.Status, issue.Priority, issue.Description)
	return &sources.AcquisitionRequest{
		OrgID:       orgID,
		Filename:    fmt.Sprintf("issue_%s.md", issue.ExternalID),
		ContentType: "text/markdown",
		Size:        int64(len(content)),
		Source:      providerName,
		Reader:      strings.NewReader(content),
	}
}

// CommitToSource converts a canonical commit into an ingestion AcquisitionRequest.
func (n *Normalizer) CommitToSource(orgID string, commit *domain.CanonicalCommit, providerName string) *sources.AcquisitionRequest {
	content := fmt.Sprintf("[%s] %s by %s <%s>\nBranch: %s\nRepo: %s",
		commit.Timestamp.Format(time.RFC3339),
		commit.Message, commit.AuthorName, commit.AuthorEmail,
		commit.Branch, commit.Repository,
	)
	shortSHA := commit.SHA
	if len(shortSHA) > 8 {
		shortSHA = shortSHA[:8]
	}
	return &sources.AcquisitionRequest{
		OrgID:       orgID,
		Filename:    fmt.Sprintf("commit_%s.txt", shortSHA),
		ContentType: "text/plain",
		Size:        int64(len(content)),
		Source:      providerName,
		Reader:      strings.NewReader(content),
	}
}

// sanitizeFilename replaces unsafe characters for file naming.
func sanitizeFilename(name string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_")
	return r.Replace(name)
}

// resolveContentType maps external content type strings to known safe MIME types.
func resolveContentType(rawType string) string {
	switch strings.ToLower(rawType) {
	case "markdown", "text/markdown", "md":
		return "text/markdown"
	case "pdf", "application/pdf":
		return "application/pdf"
	case "docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	default:
		return "text/plain"
	}
}
