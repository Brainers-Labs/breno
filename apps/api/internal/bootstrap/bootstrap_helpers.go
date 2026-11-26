package bootstrap

import (
	"bytes"

	aiProviders "company-brain/api/internal/ai/providers"
	geminiProvider "company-brain/api/internal/ai/providers/gemini"
	"company-brain/api/internal/ai/llmrouter"
	"company-brain/api/internal/ai/providers/qwen"
	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/extractor"
	postgresSearch "company-brain/api/internal/infrastructure/search"
	commitmentPkg "company-brain/api/internal/intelligence/memory/commitment"
	"company-brain/api/internal/observability/metrics"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// cacheGDSForAllOrgs runs the nightly graph-algorithms cache warm for every
// organization, not just one hardcoded ID — the previous version only ever
// warmed org 00000000-0000-0000-0000-000000000001, leaving every other org's
// /graph/gds/metrics permanently cold. Sequential and low-frequency (daily),
// so no concurrency limiting is needed even as the org count grows.
func cacheGDSForAllOrgs(ctx context.Context, pool *pgxpool.Pool, twinSvc *appGraph.TwinService, log *slog.Logger) {
	rows, err := pool.Query(ctx, `SELECT id FROM organizations`)
	if err != nil {
		log.Error("GDS cache: failed to list organizations", slog.Any("error", err))
		return
	}
	defer rows.Close()

	var orgIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			log.Error("GDS cache: failed to scan organization id", slog.Any("error", err))
			continue
		}
		orgIDs = append(orgIDs, id)
	}

	for _, id := range orgIDs {
		orgUUID, err := uuid.Parse(id)
		if err != nil {
			log.Error("GDS cache: invalid organization id", slog.String("org_id", id), slog.Any("error", err))
			continue
		}
		if err := twinSvc.CacheGDSRun(ctx, orgUUID); err != nil {
			log.Warn("GDS cache: run failed for organization", slog.String("org_id", id), slog.Any("error", err))
		}
	}
}

// sampleIngestionBacklog refreshes the ingestion backlog gauge from the
// processing_jobs queue. Only the two pending states matter for the SLO
// (queued = waiting to be claimed, processing = claimed and running); the
// terminal states are reported too, when present, so a dashboard can show the
// whole queue at a glance. Bounded label set — the states are a fixed enum
// (chk_processing_jobs_status), never free text.
func sampleIngestionBacklog(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) {
	rows, err := pool.Query(ctx, `SELECT status, count(*) FROM processing_jobs GROUP BY status`)
	if err != nil {
		log.Warn("ingestion backlog sample failed", slog.Any("error", err))
		return
	}
	defer rows.Close()

	seen := map[string]struct{}{}
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			log.Warn("ingestion backlog scan failed", slog.Any("error", err))
			return
		}
		metrics.SetIngestionBacklog(status, int(n))
		seen[status] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		log.Warn("ingestion backlog sample failed", slog.Any("error", err))
		return
	}
	// A state with no rows must read as zero, not as a stale value from before
	// the queue drained.
	for _, status := range []string{"queued", "processing", "completed", "failed", "cancelled"} {
		if _, ok := seen[status]; !ok {
			metrics.SetIngestionBacklog(status, 0)
		}
	}
}

// aiCredentialManager applies AI credentials saved in Settings to the live
// generation (qwen) and embedding (GLM) providers, and validates a candidate
// key with a real embedding call. emb is nil when the app booted with mock
// embeddings; Apply then updates only generation and a restart is needed to
// switch embeddings from mock to a real provider.
type aiCredentialManager struct {
	gen      *qwen.Provider
	emb      *postgresSearch.GLMEmbeddingProvider
	resolver *llmrouter.Resolver
}

func (m *aiCredentialManager) Apply(apiKey, baseURL, model string) {
	if m.gen != nil {
		m.gen.SetCredentials(apiKey, baseURL, model)
	}
	if m.emb != nil {
		m.emb.SetCredentials(apiKey, baseURL)
	}
	if m.resolver != nil {
		m.resolver.Invalidate()
	}
}

func (m *aiCredentialManager) InvalidateResolver() {
	if m.resolver != nil {
		m.resolver.Invalidate()
	}
}

func (m *aiCredentialManager) Test(ctx context.Context, apiKey, baseURL string) error {
	probe := postgresSearch.NewGLMEmbeddingProvider(apiKey, baseURL)
	_, err := probe.GenerateEmbedding(ctx, "connection test")
	return err
}

type docRepoSummaryAdapter struct {
	repo repositories.DocumentRepository
}

func (a *docRepoSummaryAdapter) ListDocumentSummaries(ctx context.Context, workspaceID uuid.UUID) ([]commitmentPkg.DocSummary, error) {
	if a.repo == nil {
		return nil, nil
	}
	docs, err := a.repo.ListByOrgPage(ctx, workspaceID.String(), 50, 0)
	if err != nil {
		return nil, err
	}
	out := make([]commitmentPkg.DocSummary, len(docs))
	for i, d := range docs {
		out[i] = commitmentPkg.DocSummary{ID: d.ID, Title: d.Title}
	}
	return out, nil
}

// skillsModelAdapter drafts skills with the workspace model (longer output
// than action drafts, low temperature: a procedure, not prose).
type skillsModelAdapter struct{ provider aiProviders.ModelProvider }

func (a *skillsModelAdapter) GenerateText(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	resp, err := a.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: systemPrompt, UserPrompt: userPrompt, MaxTokens: 2500, Temperature: 0.2,
	})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// audioTranscriberAdapter lets the extractor package transcribe uploaded
// audio files with the configured provider.
type audioTranscriberAdapter struct{ t aiProviders.Transcriber }

func (a audioTranscriberAdapter) TranscribeFile(ctx context.Context, path string) (string, int, error) {
	out, err := a.t.Transcribe(ctx, aiProviders.TranscribeRequest{FilePath: path})
	if err != nil {
		return "", 0, err
	}
	return out.Text, out.DurationSeconds, nil
}

// skillsTranscriberAdapter transcribes Teach Breno narration.
type skillsTranscriberAdapter struct{ t aiProviders.Transcriber }

func (a *skillsTranscriberAdapter) TranscribeFile(ctx context.Context, path string) (string, error) {
	out, err := a.t.Transcribe(ctx, aiProviders.TranscribeRequest{FilePath: path})
	if err != nil {
		return "", err
	}
	return out.Text, nil
}

// skillsFrameAdapter describes screen-recording frames with the vision
// extractor.
type skillsFrameAdapter struct {
	vision *extractor.ImageVisionExtractor
}

func (a *skillsFrameAdapter) DescribeFrame(ctx context.Context, jpeg []byte) (string, error) {
	doc, err := a.vision.Extract(ctx, bytes.NewReader(jpeg))
	if err != nil {
		return "", err
	}
	return doc.RawText, nil
}

type actionsModelProviderAdapter struct {
	provider aiProviders.ModelProvider
}

func (a *actionsModelProviderAdapter) GenerateText(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if a.provider == nil {
		return "", fmt.Errorf("no model provider")
	}
	resp, err := a.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    800,
		Temperature:  0.3,
	})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// envOr reads an optional environment variable, falling back to a default
// rather than leaving a caller to repeat the same "" check everywhere.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// askDailyCap is how many answers the public "Ask Breno" endpoint may give per UTC day
// (ASK_BRENO_DAILY_CAP; 2000 when unset).
func askDailyCap() int {
	if n, err := strconv.Atoi(os.Getenv("ASK_BRENO_DAILY_CAP")); err == nil && n > 0 {
		return n
	}
	return 2000
}

// askModel is the model Ask Breno answers with. A chat wants a fast one, and the
// platform's general model (GEMINI_MODEL, or whatever routes first) is chosen for
// other work, so ASK_BRENO_MODEL names a Gemini model just for it, used with
// GEMINI_API_KEY. Unset, or without a key, it uses the platform model like everything else.
func askModel(platform aiProviders.ModelProvider) aiProviders.ModelProvider {
	model, key := os.Getenv("ASK_BRENO_MODEL"), os.Getenv("GEMINI_API_KEY")
	if model == "" || key == "" {
		return platform
	}
	return geminiProvider.New(geminiProvider.Config{APIKey: key, Model: model})
}
