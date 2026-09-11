package commitment

import (
	"company-brain/api/internal/workspace"
)

func Wire(recaller Recaller, wsSvc *workspace.Service, finder ...ArtifactFinder) *Handler {
	return NewHandler(recaller, wsSvc, finder...)
}
