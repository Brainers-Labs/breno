package provenance

import "company-brain/api/internal/application/dto"

// Ref is src as the API shows it.
func (src Source) Ref() *dto.SourceRef {
	return &dto.SourceRef{
		Provider: src.Provider, ConnectionID: src.ConnectionID, ConnectionName: src.ConnectionName,
		URL: src.URL, Author: src.Author, UpdatedAt: src.UpdatedAt, SyncedAt: src.SyncedAt, Syncing: src.Syncing,
	}
}
