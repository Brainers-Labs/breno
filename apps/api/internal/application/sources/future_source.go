package sources

import "context"

// FutureConnectorSource is a placeholder demonstrating how future external connectors
// (Google Drive, Slack, Notion, Confluence, SharePoint, GitHub, Email) will be integrated.
//
// Each connector will implement the DocumentSource interface and will feed documents
// directly into the same ingestion pipeline without architectural changes.
//
// Example future implementations:
//   - GoogleDriveSource: polls changed files, streams content, maps to AcquisitionRequest
//   - SlackSource: consumes file_share events, downloads attachments, maps to AcquisitionRequest
//   - NotionSource: exports Notion blocks as markdown, maps to AcquisitionRequest
//   - GitHubSource: watches repository pushes, streams changed files, maps to AcquisitionRequest
type FutureConnectorSource struct {
	sourceName string
}

func (s *FutureConnectorSource) SourceName() string {
	return s.sourceName
}

func (s *FutureConnectorSource) Acquire(ctx context.Context) (*AcquisitionRequest, error) {
	// TODO: implement connector-specific acquisition logic
	return nil, nil
}
