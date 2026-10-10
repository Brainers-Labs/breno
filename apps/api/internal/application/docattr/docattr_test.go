package docattr

import (
	"context"
	"testing"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

func TestFrom(t *testing.T) {
	reqUser, pinned := uuid.New(), uuid.New()
	req := types.ToContext(context.Background(), &types.RequestContext{Identity: &types.Identity{UserID: reqUser}})

	if a := From(req); a.CreatedBy != reqUser.String() || a.Visibility != VisibilityWorkspace || a.SourceType != "" {
		t.Errorf("request identity: %+v", a)
	}
	if a := From(WithCreator(req, pinned.String())); a.CreatedBy != pinned.String() {
		t.Errorf("explicit creator must win: %+v", a)
	}
	if a := From(WithCreator(req, "")); a.CreatedBy != "" {
		t.Errorf("explicit unknown creator must not fall back to the request user: %+v", a)
	}
	if a := From(WithCreator(req, uuid.Nil.String())); a.CreatedBy != "" {
		t.Errorf("nil uuid is unknown: %+v", a)
	}
	if a := From(WithVisibility(req, VisibilityPrivate)); a.Visibility != VisibilityPrivate {
		t.Errorf("private with an owner: %+v", a)
	}
	if a := From(WithVisibility(context.Background(), VisibilityPrivate)); a.Visibility != VisibilityWorkspace {
		t.Errorf("private without an owner must fall back to workspace: %+v", a)
	}
	if a := From(WithSourceType(req, "bogus")); a.SourceType != "" {
		t.Errorf("unknown source type must be ignored: %+v", a)
	}
	if a := From(WithSourceType(req, SourceVoice)); a.SourceTypeOr(SourceUpload) != SourceVoice {
		t.Errorf("source type: %+v", a)
	}
	if _, ok := NormalizeVisibility("public"); ok {
		t.Error("unknown visibility accepted")
	}
}
