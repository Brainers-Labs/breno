package bootstrap

import (
	"log/slog"

	"company-brain/api/internal/actions"
	"company-brain/api/internal/agent/application"
	"company-brain/api/internal/agentdefs"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/application/search"
	"company-brain/api/internal/application/services"
	billingPkg "company-brain/api/internal/billing"
	"company-brain/api/internal/infrastructure/extractor"
	dochttp "company-brain/api/internal/interfaces/http"
	skillsPkg "company-brain/api/internal/skills"
)

func initSkillsBilling(container *Container, log *slog.Logger, modelProvider aiProviders.ModelProvider, transcriber aiProviders.Transcriber, billingSvc *billingPkg.Service, answerSvc *search.AnswerService, searchHandler *dochttp.SearchHandler, voiceHandler *dochttp.VoiceHandler, ingestionSvc *services.DocumentIngestionService, agentOrch *application.Orchestrator, actionsSvc *actions.Service, authSvc *platform.AuthService, agentDefsSvc *agentdefs.Service) *skillsPkg.Handler {
	// Coin charging (ADR-014): every metered operation debits the wallet
	// billingSvc already backs. Each SetBilling is optional and additive —
	// nothing here changes behavior until billingSvc itself has real
	// Stripe/Paystack keys to actually sell coins with.
	answerSvc.SetBilling(billingSvc)
	searchHandler.SetBilling(billingSvc)
	voiceHandler.SetBilling(billingSvc)
	ingestionSvc.SetBilling(billingSvc)
	agentOrch.SetBilling(billingSvc)
	actionsSvc.SetBilling(billingSvc)
	authSvc.SetBilling(billingSvc) // starter coins on workspace creation (ADR-014)

	// Skills (ADR-019): versioned organizational procedures. Agents follow
	// only approved versions.
	skillsSvc := skillsPkg.NewService(skillsPkg.NewRepository(container.PG.Pool), skillsPkg.NewPGAudit(container.PG.Pool))
	// Teach Breno: demonstrations → candidate skill versions (reviewed like
	// any other draft). Video needs ffmpeg on PATH.
	var teachModel skillsPkg.Model
	if modelProvider != nil {
		teachModel = &skillsModelAdapter{provider: modelProvider}
	}
	var teachTranscriber skillsPkg.Transcriber
	if transcriber != nil && transcriber.SupportsLocalFile() {
		teachTranscriber = &skillsTranscriberAdapter{t: transcriber}
	}
	teacher := skillsPkg.NewTeacher(skillsSvc, teachModel, teachTranscriber,
		&skillsFrameAdapter{vision: extractor.NewImageVisionExtractor()}, log)
	skillsHandler := skillsPkg.NewHandler(skillsSvc, teacher)
	agentDefsSvc.SetSkills(skillsSvc)
	return skillsHandler
}
