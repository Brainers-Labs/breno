package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// KnowledgeRoutes mounts the knowledge surface (documents, quiz, hygiene,
// spaces, collections, processing) with its permission guards, so the
// server and the role tests share one route table. The rules it enforces
// are spaces.WriteRule for per-document writes and Manage (managers only)
// for workspace-wide effects; internal/team describes them for the UI.
// Viewers are refused every non-allowlisted mutation earlier, by
// middleware.Authenticate.
type KnowledgeRoutes struct {
	Documents   *DocumentHandler
	Capture     *CaptureHandler
	Processing  *ProcessingHandler
	Quiz        *QuizHandler
	Spaces      *SpacesHandler
	Collections *CollectionsHandler
	Hygiene     *HygieneHandler
	// UploadLimits serves the accepted formats and size limit (optional).
	UploadLimits *UploadLimitsHandler
	// Manage admits workspace managers only (middleware.RequireManager).
	Manage func(http.Handler) http.Handler
}

// Mount registers the routes on r (already authenticated).
func (k KnowledgeRoutes) Mount(r chi.Router) {
	d := k.Documents
	read := d.RequireDocAccess("id", DocRead)
	write := d.RequireDocAccess("id", DocWrite)
	del := d.RequireDocAccess("id", DocDelete)

	// Documents — ingestion + CRUD. Creating is open to every member;
	// per-item changes go through the write rule.
	r.Route("/documents", func(r chi.Router) {
		r.Post("/upload", d.Upload)
		r.Post("/upload/bulk", d.UploadBulk)
		if k.UploadLimits != nil {
			r.Get("/upload/limits", k.UploadLimits.Get)
			r.Post("/upload/token", k.UploadLimits.Token)
		}
		r.Post("/capture", k.Capture.Capture)
		r.Post("/capture/bulk", k.Capture.CaptureBulk)
		r.Get("/", d.ListDocuments)
		// Registered before /{id} so "cards"/"trash" are not read as ids.
		r.Get("/cards", d.ListCards)
		// Trash (M2): readable trashed items, restorable for 30 days.
		r.Get("/trash", d.ListTrash)
		r.Get("/clearance", d.Clearance)
		// Bulk AI actions (PE audit item 10): each id is write-checked.
		r.Post("/bulk-action", k.Processing.BulkAction)
		r.With(read).Get("/{id}", d.GetDocument)
		// Rename / sensitivity / visibility. Sensitivity and visibility
		// also need the item's owner or a manager (PatchDocument).
		r.With(write).Patch("/{id}", d.PatchDocument)
		// Restore from the trash: its own guard (the document is deleted),
		// the delete rule (RestoreDocument).
		r.Post("/{id}/restore", d.RestoreDocument)
		// Delete for good, now: owner or admin only, refused under legal hold
		// (PurgeDocument). Also its own guard — the item is in the trash, so
		// RequireDocAccess, which only sees live documents, cannot serve it.
		r.Delete("/{id}/permanent", d.PurgeDocument)
		r.With(read).Get("/{id}/text", d.GetText)
		// Block editor (Phase 2): load/save for note-like documents only.
		r.With(read).Get("/{id}/content", d.GetContent)
		r.With(write).Patch("/{id}/content", d.UpdateContent)
		// Note versions: the text before each edit; restoring re-indexes.
		r.With(read).Get("/{id}/versions", d.ListVersions)
		r.With(write).Post("/{id}/versions/{version}/restore", d.RestoreVersion)
		// "Write with Breno": AI-drafted content for the note editor.
		r.With(write).Post("/{id}/write-assist", d.WriteAssist)
		r.With(write).Patch("/{id}/tags", d.UpdateTags)
		r.With(read).Get("/{id}/status", d.GetDocumentStatus)
		r.With(read).Get("/{id}/analysis", k.Processing.GetDocumentAnalysis)
		// Quiz (PE5): per-card multiple-choice questions.
		r.With(read).Get("/{id}/quiz", k.Quiz.GetQuiz)
		r.With(read).Post("/{id}/quiz/generate", k.Quiz.GenerateQuiz)
		r.With(read).Post("/{id}/quiz/questions", k.Quiz.CreateQuestion)
		r.With(write).Post("/{id}/quiz/share", k.Quiz.CreateShare)
		// Library share link (item 8): public, no login to view.
		r.With(write).Post("/{id}/share", d.CreateShare)
		// Manual document links (PE audit item 1a).
		r.With(read).Get("/{id}/links", d.ListLinks)
		r.With(write).Post("/{id}/links", d.CreateLink)
		r.With(write).Delete("/{id}/links/{target_id}", d.DeleteLink)
		// Delete moves the item to the trash.
		r.With(del).Delete("/{id}", d.DeleteDocument)
		// ADR-010: space assignment + per-object sharing. Assigning also
		// needs contributor+ in the target space (spaces.AssignDocument).
		r.With(write).Put("/{id}/space", k.Spaces.AssignDocument)
		r.With(write).Post("/{id}/shares", k.Spaces.ShareDocument)
		r.With(read).Get("/{id}/shares", k.Spaces.ListShares)
		r.With(write).Delete("/{id}/shares/{share_id}", k.Spaces.RevokeShare)
	})

	// Spaced repetition — question-scoped, cross-document (056)
	r.Route("/quiz", func(r chi.Router) {
		r.Get("/due", k.Quiz.ListDue)
		r.Post("/questions/{question_id}/review", k.Quiz.RecordReview)
		r.Post("/questions/{question_id}/coach", k.Quiz.Coach)
	})

	// Knowledge pruning (P8) — workspace-wide, managers only.
	r.Route("/hygiene", func(r chi.Router) {
		r.With(k.Manage).Post("/run", k.Hygiene.Run)
	})

	// Knowledge spaces (ADR-010): any member creates one (and owns it);
	// membership is managed by the space's owners or workspace managers
	// (enforced in spaces.Service).
	r.Route("/spaces", func(r chi.Router) {
		r.Post("/", k.Spaces.CreateSpace)
		r.Get("/", k.Spaces.ListSpaces)
		r.Post("/{id}/members", k.Spaces.AddMember)
		r.Get("/{id}/members", k.Spaces.ListMembers)
		r.Delete("/{id}/members/{user_id}", k.Spaces.RemoveMember)
	})

	// Collections (PE audit item 1b): personal folders, owner-scoped in
	// collections.Service.
	r.Route("/collections", func(r chi.Router) {
		r.Post("/", k.Collections.CreateCollection)
		r.Get("/", k.Collections.ListCollections)
		r.Patch("/{id}", k.Collections.RenameCollection)
		r.Delete("/{id}", k.Collections.DeleteCollection)
		r.Post("/{id}/documents", k.Collections.AddDocument)
		r.Get("/{id}/documents", k.Collections.ListDocuments)
		r.Delete("/{id}/documents/{doc_id}", k.Collections.RemoveDocument)
	})

	// Processing — AI pipeline control
	r.Route("/processing", func(r chi.Router) {
		r.With(d.RequireDocAccess("documentId", DocWrite)).Post("/run/{documentId}", k.Processing.TriggerProcessing)
		r.Get("/status/{jobId}", k.Processing.GetProcessingStatus)
	})
}
