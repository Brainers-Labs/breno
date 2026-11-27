package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/application/collections"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type fakeCollections struct {
	createErr, listErr, renameErr, deleteErr, addErr, removeErr, listDocsErr error
}

func (f *fakeCollections) Create(context.Context, string, string, string) (*collections.Collection, error) {
	return &collections.Collection{}, f.createErr
}
func (f *fakeCollections) List(context.Context, string, string) ([]*collections.Collection, error) {
	return []*collections.Collection{{}}, f.listErr
}
func (f *fakeCollections) Rename(context.Context, string, string, string, string) error {
	return f.renameErr
}
func (f *fakeCollections) Delete(context.Context, string, string, string) error {
	return f.deleteErr
}
func (f *fakeCollections) AddDocument(context.Context, string, string, string, string) error {
	return f.addErr
}
func (f *fakeCollections) RemoveDocument(context.Context, string, string, string, string) error {
	return f.removeErr
}
func (f *fakeCollections) ListDocumentIDs(context.Context, string, string, string) ([]string, error) {
	return []string{"doc"}, f.listDocsErr
}

func collectionsRouter(h *CollectionsHandler) http.Handler {
	r := chi.NewRouter()
	r.Post("/collections", h.CreateCollection)
	r.Get("/collections", h.ListCollections)
	r.Patch("/collections/{id}", h.RenameCollection)
	r.Delete("/collections/{id}", h.DeleteCollection)
	r.Post("/collections/{id}/documents", h.AddDocument)
	r.Delete("/collections/{id}/documents/{doc_id}", h.RemoveDocument)
	r.Get("/collections/{id}/documents", h.ListDocuments)
	return r
}

func collectionsRequest(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = withIdentity(req, uuid.New())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestCollectionsHandler_SuccessPaths(t *testing.T) {
	f := &fakeCollections{}
	r := collectionsRouter(NewCollectionsHandler(f))
	docID := uuid.NewString()
	cases := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/collections", `{"name":"Research"}`, http.StatusCreated},
		{http.MethodGet, "/collections", "", http.StatusOK},
		{http.MethodPatch, "/collections/c1", `{"name":"Renamed"}`, http.StatusOK},
		{http.MethodDelete, "/collections/c1", "", http.StatusOK},
		{http.MethodPost, "/collections/c1/documents", `{"doc_id":"` + docID + `"}`, http.StatusOK},
		{http.MethodDelete, "/collections/c1/documents/" + docID, "", http.StatusOK},
		{http.MethodGet, "/collections/c1/documents", "", http.StatusOK},
	}
	for _, tc := range cases {
		if rec := collectionsRequest(t, r, tc.method, tc.path, tc.body); rec.Code != tc.want {
			t.Fatalf("%s %s = %d: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestCollectionsHandler_ErrorPaths(t *testing.T) {
	r := collectionsRouter(NewCollectionsHandler(&fakeCollections{}))
	if rec := collectionsRequest(t, r, http.MethodPost, "/collections", `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad create json = %d", rec.Code)
	}
	if rec := collectionsRequest(t, r, http.MethodPost, "/collections/c1/documents", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing doc id = %d", rec.Code)
	}

	f := &fakeCollections{
		createErr:   errors.New("bad name"),
		listErr:     errors.New("db"),
		renameErr:   pgx.ErrNoRows,
		deleteErr:   pgx.ErrNoRows,
		addErr:      pgx.ErrNoRows,
		removeErr:   pgx.ErrNoRows,
		listDocsErr: pgx.ErrNoRows,
	}
	r = collectionsRouter(NewCollectionsHandler(f))
	if rec := collectionsRequest(t, r, http.MethodPost, "/collections", `{"name":""}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("create error = %d", rec.Code)
	}
	if rec := collectionsRequest(t, r, http.MethodGet, "/collections", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("list error = %d", rec.Code)
	}
	if rec := collectionsRequest(t, r, http.MethodPatch, "/collections/c1", `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("rename no rows = %d", rec.Code)
	}
	if rec := collectionsRequest(t, r, http.MethodDelete, "/collections/c1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("delete no rows = %d", rec.Code)
	}
	if rec := collectionsRequest(t, r, http.MethodPost, "/collections/c1/documents", `{"doc_id":"`+uuid.NewString()+`"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("add no rows = %d", rec.Code)
	}
	if rec := collectionsRequest(t, r, http.MethodDelete, "/collections/c1/documents/d1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("remove no rows = %d", rec.Code)
	}
	if rec := collectionsRequest(t, r, http.MethodGet, "/collections/c1/documents", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("list docs no rows = %d", rec.Code)
	}
}
