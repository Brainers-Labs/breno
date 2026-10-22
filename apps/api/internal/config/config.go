package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App        AppConfig
	DB         DBConfig
	Redis      RedisConfig
	Neo4j      Neo4jConfig
	AI         AIConfig
	Transcribe TranscribeConfig
	Log        LogConfig
	Build      BuildInfo
	Zoom       ZoomConfig
	WhatsApp   WhatsAppConfig
	Search     SearchConfig
	// SecurityWarnings are the production-safety rules a non-production
	// deployment is currently breaking. Bootstrap logs each once at WARN.
	SecurityWarnings []string
}

type TranscribeConfig struct {
	Provider  string // "dashscope", "openai", or "gemini"
	APIKey    string
	APIBase   string
	ModelName string
}

// defaultTranscribeProvider prefers OpenAI when OPENAI_API_KEY is configured,
// then Gemini when GEMINI_API_KEY is configured, and falls back to DashScope.
func defaultTranscribeProvider() string {
	if os.Getenv("OPENAI_API_KEY") != "" {
		return "openai"
	}
	if os.Getenv("GEMINI_API_KEY") != "" {
		return "gemini"
	}
	return "dashscope"
}

// resolveAIProvider picks the chat provider from whichever credential is
// configured, returning its key, OpenAI-compatible base URL and model.
//
// Each provider's endpoint and model default alongside its key so that dropping
// in a single API key is enough; an explicit *_API_BASE / *_MODEL_NAME still
// overrides. Order is precedence, not preference.
func resolveAIProvider() (key, base, model string) {
	switch {
	case os.Getenv("GEMINI_API_KEY") != "":
		return os.Getenv("GEMINI_API_KEY"),
			getEnv("GEMINI_API_BASE", "https://generativelanguage.googleapis.com/v1beta/openai"),
			getEnv("GEMINI_MODEL_NAME", "gemini-flash-latest")

	case os.Getenv("QWEN_API_KEY") != "":
		return os.Getenv("QWEN_API_KEY"),
			getEnv("QWEN_API_BASE", "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"),
			getEnv("QWEN_MODEL_NAME", "qwen-plus")

	case os.Getenv("GLM_API_KEY") != "":
		return os.Getenv("GLM_API_KEY"),
			getEnv("GLM_API_BASE", "https://open.bigmodel.cn/api/paas/v4"),
			getEnv("GLM_MODEL_NAME", "glm-4")
	}

	// No key configured: keep the historical defaults so development boots.
	return "", getEnv("QWEN_API_BASE", "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"),
		getEnv("QWEN_MODEL_NAME", "qwen-plus")
}

type AppConfig struct {
	Env         string
	Port        string
	Debug       bool
	StoragePath string
	Storage     StorageConfig
}

// StorageConfig picks the file-storage backend. Driver "local" (default)
// keeps everything on disk under AppConfig.StoragePath; "s3" targets any
// S3-compatible object store — real AWS S3, Cloudflare R2 (set Endpoint to
// the account's R2 endpoint, Region "auto"), or a local MinIO for dev.
type StorageConfig struct {
	Driver            string // "local" or "s3"
	S3Endpoint        string
	S3Bucket          string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string
}

type DBConfig struct {
	Host       string
	Port       string
	User       string
	Password   string
	Name       string
	SSLMode    string
	RLSEnforce bool
	// MigrateOnStart applies pending migrations during API startup. True in
	// development — one command to get a working database — and false
	// everywhere else, where the schema is a pre-deploy step (`cmd/migrate`)
	// run by a role that has DDL and before any new replica takes traffic.
	// See container.go for what happens to a non-development API that starts
	// on a schema it does not match.
	MigrateOnStart bool
}

type RedisConfig struct {
	Host     string
	Port     string
	Password string
	DB       int
}

type Neo4jConfig struct {
	URI      string
	User     string
	Password string
}

type AIConfig struct {
	APIKey    string
	APIBase   string
	ModelName string
	// ChunkConcurrency is how many sections of one document are embedded and
	// analysed at once (AI_CHUNK_CONCURRENCY, default 4, at most 16). Sections
	// used to run one at a time, which made a long document take an hour.
	ChunkConcurrency int
	// OCRMaxPages is how many pages of one scanned PDF are read (OCR_MAX_PAGES,
	// default 100, at most 1000). Reading runs in the background worker.
	OCRMaxPages int
	// MaxAnalysedSections is how many sections of one document get the full
	// analysis (AI_MAX_ANALYSED_SECTIONS, default 150, at most 5000).
	MaxAnalysedSections int
}

// maxAnalysedSectionsFromEnv reads AI_MAX_ANALYSED_SECTIONS; anything that is
// not a whole number from 1 to 5000 falls back to the default of 150.
func maxAnalysedSectionsFromEnv() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("AI_MAX_ANALYSED_SECTIONS")))
	if err != nil || n < 1 || n > 5000 {
		return 150
	}
	return n
}

// ocrMaxPagesFromEnv reads OCR_MAX_PAGES; anything that is not a whole number
// from 1 to 1000 falls back to the default of 100.
func ocrMaxPagesFromEnv() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("OCR_MAX_PAGES")))
	if err != nil || n < 1 || n > 1000 {
		return 100
	}
	return n
}

// chunkConcurrencyFromEnv reads AI_CHUNK_CONCURRENCY. Anything that is not a
// whole number from 1 to 16 falls back to the default of 4 rather than failing
// startup over a tuning knob.
func chunkConcurrencyFromEnv() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("AI_CHUNK_CONCURRENCY")))
	if err != nil || n < 1 || n > 16 {
		return 4
	}
	return n
}

type LogConfig struct {
	Level  string
	Format string // "json" or "text"
	// SentryDSN mirrors the frontend's env-gated Sentry setup: empty
	// disables it, sentry-go's own no-op behavior for an unset DSN.
	SentryDSN string
}

// ZoomConfig wires the Zoom Cloud Recording webhook: a completed cloud
// recording is downloaded and fed into the same meeting-minutes pipeline as
// an uploaded audio file. Inert (routes registered but no-op) until all four
// are set — same unset-key-degrades-quietly contract as Storage/Sentry.
//
// Recordings are routed per workspace: each workspace links its Zoom account
// id (Settings → Workspace; zoom_accounts, migration 089) and the webhook
// routes by the payload's account_id, rejecting unlinked accounts. The former
// ZOOM_MEETING_ORG_ID (every recording to one hardcoded org) was removed and
// is ignored if still set.
type ZoomConfig struct {
	AccountID     string
	ClientID      string
	ClientSecret  string
	WebhookSecret string
}

// WhatsAppConfig wires the WhatsApp Business Cloud API webhook (PE Phase G):
// links go through the same capture pipeline as any pasted URL, voice notes
// through the existing transcription provider, plain text as a note. Built
// ahead of Meta Business verification per the founder's instruction — inert
// (GET verify handshake refuses, POST responds 503) until every one of these
// is set, same unset-credential contract as Zoom/Storage/Sentry.
type WhatsAppConfig struct {
	VerifyToken   string
	AccessToken   string
	PhoneNumberID string
	AppSecret     string
	// DisplayNumber is the human-readable number Settings tells a user to
	// text — PhoneNumberID is an opaque Graph API id, not dialable.
	DisplayNumber string
}

// SearchConfig switches retrieval behaviour that is under evaluation rather
// than settled (8C). Fusion is "weights" (default) or "rrf"; RRFK overrides the
// reciprocal-rank constant, which exists only so an A/B can sweep it.
type SearchConfig struct {
	Fusion string
	RRFK   int
}

type BuildInfo struct {
	Version   string
	GitCommit string
	BuildTime string
	Service   string
}

// LoadConfig loads environment values and returns a strongly-typed Config struct
func LoadConfig() (*Config, error) {
	// Load .env file if it exists
	if err := godotenv.Load(); err != nil {
		if err2 := godotenv.Load("../../.env"); err2 != nil {
			_ = godotenv.Load("../.env")
		}
	}

	// 1. App Configuration
	appEnv := getEnv("APP_ENV", "development")
	appPort := getEnv("APP_PORT", "8080")
	appDebugStr := getEnv("APP_DEBUG", "true")
	appDebug, _ := strconv.ParseBool(appDebugStr)
	appStoragePath := getEnv("STORAGE_PATH", "./storage")
	storageDriver := getEnv("STORAGE_DRIVER", "local")
	s3Endpoint := getEnv("S3_ENDPOINT", "")
	s3Bucket := getEnv("S3_BUCKET", "")
	s3Region := getEnv("S3_REGION", "")
	s3AccessKeyID := getEnv("S3_ACCESS_KEY_ID", "")
	s3SecretAccessKey := getEnv("S3_SECRET_ACCESS_KEY", "")

	// 2. Database Configuration
	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "postgres")
	dbPassword := getEnv("DB_PASSWORD", "postgres")
	dbName := getEnv("DB_NAME", "company_brain_dev")
	dbSSLMode := getEnv("DB_SSLMODE", "disable")
	dbRLSEnforce, _ := strconv.ParseBool(getEnv("DB_RLS_ENFORCE", "false"))
	// Auto-migrate is a development convenience, not a deployment mechanism:
	// outside development every replica would race to alter the schema during
	// rollout, as a role that must not have DDL. cmd/migrate is the deploy
	// step; MIGRATE_ON_START=true stays available for a non-production
	// environment that is not using it.
	migrateOnStart, _ := strconv.ParseBool(getEnv("MIGRATE_ON_START", strconv.FormatBool(appEnv == "development")))

	// 3. Redis Configuration
	redisHost := getEnv("REDIS_HOST", "localhost")
	redisPort := getEnv("REDIS_PORT", "6379")
	redisPassword := getEnv("REDIS_PASSWORD", "")
	redisDBStr := getEnv("REDIS_DB", "0")
	redisDB, _ := strconv.Atoi(redisDBStr)

	// 4. Neo4j Configuration
	neo4jURI := getEnv("NEO4J_URI", "bolt://localhost:7687")
	neo4jUser := getEnv("NEO4J_USER", "neo4j")
	neo4jPassword := getEnv("NEO4J_PASSWORD", "company_brain_pass")

	// 5. AI Configuration. Every supported provider speaks the OpenAI chat
	// protocol, so they differ only in endpoint, model and key. The first key
	// present wins, and its endpoint/model defaults travel with it — setting
	// one variable is enough to switch provider. GEMINI_* is checked first as
	// the current default; QWEN_* and GLM_* stay for existing deployments.
	aiAPIKey, aiAPIBase, aiModelName := resolveAIProvider()

	// Fail fast on missing critical AI credential key in production
	if aiAPIKey == "" && appEnv == "production" {
		return nil, fmt.Errorf("missing required environment variable: GEMINI_API_KEY (or QWEN_API_KEY / GLM_API_KEY)")
	}

	// TLS is mandatory outside development: refuse to boot a production
	// deployment that talks to Postgres or Neo4j in cleartext (H1.4).
	if appEnv != "development" {
		if dbSSLMode == "disable" || dbSSLMode == "" {
			return nil, fmt.Errorf("DB_SSLMODE=%q is not permitted when APP_ENV=%q; use require, verify-ca, or verify-full", dbSSLMode, appEnv)
		}
		if strings.HasPrefix(neo4jURI, "bolt://") || strings.HasPrefix(neo4jURI, "neo4j://") {
			return nil, fmt.Errorf("NEO4J_URI must use TLS (bolt+s:// or neo4j+s://) when APP_ENV=%q, got %q", appEnv, neo4jURI)
		}
	}

	// Production safety (tenant isolation + secrets at rest): refuse to boot
	// a production API that would silently run without them.
	securityWarnings, err := checkProductionSafety(safetyInputs{
		Env:            appEnv,
		RLSEnforce:     dbRLSEnforce,
		CredentialKey:  os.Getenv("CREDENTIAL_ENCRYPTION_KEY"),
		CredentialKeys: os.Getenv("CREDENTIAL_ENCRYPTION_KEYS"),
		DBUser:         dbUser,
		DBPassword:     dbPassword,
		Neo4jPassword:  neo4jPassword,
		JWTSecret:      os.Getenv("JWT_SECRET"),
	})
	if err != nil {
		return nil, err
	}

	// 6. Log Configuration
	logLevel := getEnv("LOG_LEVEL", "info")
	logFormat := getEnv("LOG_FORMAT", "json") // defaults to "json" (text can be configured for dev)
	sentryDSN := getEnv("SENTRY_DSN", "")

	// 7. Build Details
	buildVersion := getEnv("BUILD_VERSION", "1.0.0")
	gitCommit := getEnv("GIT_COMMIT", "unknown")
	buildTime := getEnv("BUILD_TIME", time.Now().UTC().Format(time.RFC3339))
	serviceName := getEnv("SERVICE_NAME", "company-brain-api")

	// 5b. Transcribe Configuration — defaults branch per-provider (each
	// provider's API base/model live at a different URL/name entirely; a
	// single unconditional default previously always resolved to
	// DashScope's, silently breaking TRANSCRIBE_PROVIDER=openai unless both
	// TRANSCRIBE_API_BASE and TRANSCRIBE_MODEL_NAME were also set by hand).
	transcribeProvider := getEnv("TRANSCRIBE_PROVIDER", defaultTranscribeProvider())
	var transcribeAPIKey, transcribeAPIBase, transcribeModelName string
	switch transcribeProvider {
	case "gemini":
		transcribeAPIKey = getEnv("TRANSCRIBE_API_KEY", os.Getenv("GEMINI_API_KEY"))
		transcribeAPIBase = getEnv("TRANSCRIBE_API_BASE", "https://generativelanguage.googleapis.com/v1beta")
		transcribeModelName = getEnv("TRANSCRIBE_MODEL_NAME", "gemini-3.1-flash-lite")
	case "openai":
		transcribeAPIKey = getEnv("TRANSCRIBE_API_KEY", os.Getenv("OPENAI_API_KEY"))
		transcribeAPIBase = getEnv("TRANSCRIBE_API_BASE", "https://api.openai.com/v1/audio/transcriptions")
		transcribeModelName = getEnv("TRANSCRIBE_MODEL_NAME", "whisper-1")
	default: // "dashscope"
		transcribeAPIKey = getEnv("TRANSCRIBE_API_KEY", os.Getenv("QWEN_API_KEY"))
		// International host, matching the QWEN_API_BASE default: DashScope
		// keys are region-bound, and pointing an intl key at the mainland
		// host is a guaranteed InvalidApiKey.
		transcribeAPIBase = getEnv("TRANSCRIBE_API_BASE", "https://dashscope-intl.aliyuncs.com/api/v1/services/audio/asr/transcription")
		transcribeModelName = getEnv("TRANSCRIBE_MODEL_NAME", "paraformer-v2")
	}

	// 8. Zoom Cloud Recording webhook (unset -> inert).
	zoomAccountID := getEnv("ZOOM_ACCOUNT_ID", "")
	zoomClientID := getEnv("ZOOM_CLIENT_ID", "")
	zoomClientSecret := getEnv("ZOOM_CLIENT_SECRET", "")
	zoomWebhookSecret := getEnv("ZOOM_WEBHOOK_SECRET", "")

	// 9. WhatsApp Cloud API webhook (unset -> inert).
	whatsappVerifyToken := getEnv("WHATSAPP_VERIFY_TOKEN", "")
	whatsappAccessToken := getEnv("WHATSAPP_ACCESS_TOKEN", "")
	whatsappPhoneNumberID := getEnv("WHATSAPP_PHONE_NUMBER_ID", "")
	whatsappAppSecret := getEnv("WHATSAPP_APP_SECRET", "")
	whatsappDisplayNumber := getEnv("WHATSAPP_DISPLAY_NUMBER", "")

	// 10. Retrieval fusion (8C). "weights" is the default so that deploying
	// this code changes no answer; "rrf" is opt-in per environment until the
	// eval set shows it retrieves better (docs/baselines/).
	searchFusion := getEnv("SEARCH_FUSION", "weights")
	searchRRFK, _ := strconv.Atoi(getEnv("SEARCH_RRF_K", "60"))

	cfg := &Config{
		App: AppConfig{
			Env:         appEnv,
			Port:        appPort,
			Debug:       appDebug,
			StoragePath: appStoragePath,
			Storage: StorageConfig{
				Driver:            storageDriver,
				S3Endpoint:        s3Endpoint,
				S3Bucket:          s3Bucket,
				S3Region:          s3Region,
				S3AccessKeyID:     s3AccessKeyID,
				S3SecretAccessKey: s3SecretAccessKey,
			},
		},
		DB: DBConfig{
			Host:           dbHost,
			Port:           dbPort,
			User:           dbUser,
			Password:       dbPassword,
			Name:           dbName,
			SSLMode:        dbSSLMode,
			RLSEnforce:     dbRLSEnforce,
			MigrateOnStart: migrateOnStart,
		},
		SecurityWarnings: securityWarnings,
		Redis: RedisConfig{
			Host:     redisHost,
			Port:     redisPort,
			Password: redisPassword,
			DB:       redisDB,
		},
		Neo4j: Neo4jConfig{
			URI:      neo4jURI,
			User:     neo4jUser,
			Password: neo4jPassword,
		},
		AI: AIConfig{
			APIKey:              aiAPIKey,
			APIBase:             aiAPIBase,
			ModelName:           aiModelName,
			ChunkConcurrency:    chunkConcurrencyFromEnv(),
			OCRMaxPages:         ocrMaxPagesFromEnv(),
			MaxAnalysedSections: maxAnalysedSectionsFromEnv(),
		},
		Transcribe: TranscribeConfig{
			Provider:  transcribeProvider,
			APIKey:    transcribeAPIKey,
			APIBase:   transcribeAPIBase,
			ModelName: transcribeModelName,
		},
		Log: LogConfig{
			Level:     logLevel,
			Format:    logFormat,
			SentryDSN: sentryDSN,
		},
		Build: BuildInfo{
			Version:   buildVersion,
			GitCommit: gitCommit,
			BuildTime: buildTime,
			Service:   serviceName,
		},
		Zoom: ZoomConfig{
			AccountID:     zoomAccountID,
			ClientID:      zoomClientID,
			ClientSecret:  zoomClientSecret,
			WebhookSecret: zoomWebhookSecret,
		},
		WhatsApp: WhatsAppConfig{
			VerifyToken:   whatsappVerifyToken,
			AccessToken:   whatsappAccessToken,
			PhoneNumberID: whatsappPhoneNumberID,
			AppSecret:     whatsappAppSecret,
			DisplayNumber: whatsappDisplayNumber,
		},
		Search: SearchConfig{Fusion: searchFusion, RRFK: searchRRFK},
	}

	return cfg, nil
}

func getEnv(key, defaultVal string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return defaultVal
}
