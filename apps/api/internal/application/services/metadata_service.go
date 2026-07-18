package services

import (
	"strings"

	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/infrastructure/extractor"
)

// MetadataService builds document metadata from extracted data and acquisition inputs
type MetadataService struct{}

func NewMetadataService() *MetadataService {
	return &MetadataService{}
}

type DocumentMetadata struct {
	Filename       string
	OriginalName   string
	MIMEType       string
	Extension      string
	Size           int64
	ContentHash    string
	StoragePath    string
	WordCount      int
	CharacterCount int
	PageCount      int
	Language       string
	Title          string
	Author         string
	CreationDate   string
}

// Build assembles the metadata struct from acquisition request and extracted content
func (s *MetadataService) Build(req *sources.AcquisitionRequest, storagePath, hash string, extracted extractor.ExtractedDocument) DocumentMetadata {
	title := req.Filename
	if t, ok := extracted.Metadata["title"]; ok && t != "" {
		title = t
	} else {
		// Fall back to the filename, but drop a plain-text extension so an
		// imported/shared bundle document reads "Charter", not "Charter.md".
		for _, ext := range []string{".md", ".markdown", ".txt"} {
			if strings.HasSuffix(strings.ToLower(title), ext) {
				title = title[:len(title)-len(ext)]
				break
			}
		}
	}

	return DocumentMetadata{
		Filename:       req.Filename,
		OriginalName:   req.Filename,
		MIMEType:       req.ContentType,
		Size:           req.Size,
		ContentHash:    hash,
		StoragePath:    storagePath,
		WordCount:      extracted.WordCount,
		CharacterCount: extracted.CharacterCount,
		PageCount:      extracted.PageCount,
		Language:       extracted.Language,
		Title:          title,
		Author:         extracted.Metadata["author"],
		CreationDate:   extracted.Metadata["created_at"],
	}
}
