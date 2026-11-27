package bootstrap

import (
	"context"
	"log/slog"

	agentApp "company-brain/api/internal/agent/application"
	agentAgents "company-brain/api/internal/agent/application/agents"
	agentTools "company-brain/api/internal/agent/application/tools"
	agentInfra "company-brain/api/internal/agent/infrastructure"
	agentDefsPkg "company-brain/api/internal/agentdefs"
	"company-brain/api/internal/ai/llmrouter"
	aiProviders "company-brain/api/internal/ai/providers"
	notificationsApp "company-brain/api/internal/application/notifications"
	searchApp "company-brain/api/internal/application/search"
	"company-brain/api/internal/application/services"
	connApp "company-brain/api/internal/connector/application"
	connInfra "company-brain/api/internal/connector/infrastructure"
	"company-brain/api/internal/events"
	"company-brain/api/internal/infrastructure/storage"
	decisionApp "company-brain/api/internal/intelligence/decision"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	planningApp "company-brain/api/internal/intelligence/planning"
	policyEnforcement "company-brain/api/internal/intelligence/policy/enforcement"
	reasoningApp "company-brain/api/internal/intelligence/reasoning"
	reflectionApp "company-brain/api/internal/intelligence/reflection"
	"company-brain/api/internal/metering"
)

type agentRuntime struct {
	agentRepo        *agentInfra.PostgresAgentRepository
	agentRegistry    *agentApp.AgentRegistry
	agentDefsSvc     *agentDefsPkg.Service
	workflowEngine   *agentApp.WorkflowEngine
	reasoningEngine  *reasoningApp.ReasoningEngine
	planningEngine   *planningApp.PlanningEngine
	decisionEngine   *decisionApp.DecisionEngine
	reflectionEngine *reflectionApp.ReflectionEngine
	customAgent      *agentAgents.CustomAgent
}

func initAgentRuntime(container *Container, log *slog.Logger, agentModelResolver *llmrouter.Resolver, storageSvc storage.Storage, connectorRepo *connInfra.PostgresConnectorRepository, connectorRegistry *connApp.ConnectorRegistry, notificationsSvc *notificationsApp.Service, contextOrchestrator *searchApp.ContextOrchestrator, memoryEngine *memoryApp.MemoryEngine, policyPEP *policyEnforcement.PolicyEnforcementPoint, eventBus *events.AsynchronousEventBus, meterSvc *metering.Service, modelProvider aiProviders.ModelProvider, ingestionSvc *services.DocumentIngestionService) *agentRuntime {
	agentRepo := agentInfra.NewPostgresAgentRepository(container.PG.Pool)
	agentRegistry := agentApp.NewAgentRegistry()
	// Real, LLM-backed core agents — each resolves its provider per-org via the
	// registry/bindings (agentModelResolver), so an org's custom LLM routing
	// applies to agent runs and workflow steps. Search/Document ground their
	// answers in real org data via the tool retrievers.
	knowledgeTool := agentTools.NewKnowledgeSearch(container.PG)
	graphTool := agentTools.NewGraphSearch(container.PG)
	docsTool := agentTools.NewListDocuments(container.PG)
	// connectorStatusTool grounds ConnectorAgent in the real connector
	// catalog (connectorRegistry) and this org's actual connection state
	// (connectorRepo) — both already wired above for the real Connectors
	// page — instead of letting it invent advice for something that was
	// never a real, connectable integration (e.g. "connect WhatsApp").
	connectorStatusTool := agentTools.NewConnectorStatus(connectorRepo, connectorRegistry)
	agentRegistry.Register(agentAgents.NewExecutiveAgent(agentModelResolver))
	agentRegistry.Register(agentAgents.NewDocumentAgent(agentModelResolver, docsTool))
	agentRegistry.Register(agentAgents.NewSearchAgent(agentModelResolver, knowledgeTool, graphTool))
	agentRegistry.Register(agentAgents.NewComplianceAgent(agentModelResolver))
	agentRegistry.Register(agentAgents.NewConnectorAgent(agentModelResolver, connectorStatusTool))
	// ReportAgent is the first agent that produces a real file rather than
	// just text: same grounding retrievers as SearchAgent, but the drafted,
	// evidence-gated report is rendered as a downloadable .docx (docgen) and
	// persisted through the same Storage driver (local/S3) as everything else.
	agentRegistry.Register(agentAgents.NewReportAgent(agentModelResolver, storageSvc, knowledgeTool, graphTool))
	// QuizAgent is the Agent Runtime counterpart to the Review/spaced-
	// repetition feature — same evidence-gated retrieve-then-generate shape
	// as SearchAgent, for "quiz me on X right now" rather than the scheduled
	// review queue. One of the four agents personal accounts see.
	agentRegistry.Register(agentAgents.NewQuizAgent(agentModelResolver, knowledgeTool, graphTool))
	// NotificationAgent: "remind me about X on <date/time>" — schedules a
	// row notificationsScheduler fires later; available to both account
	// types (see agent_handler.go's personalAgentNames).
	agentRegistry.Register(agentAgents.NewNotificationAgent(agentModelResolver, notificationsSvc))
	// Governed agents (ADR-013): versioned definitions over these runtimes.
	// "Custom" follows a definition's instructions and may propose actions,
	// which actionpolicy then decides one by one.
	agentDefsSvc := agentDefsPkg.NewService(agentDefsPkg.NewPGRepository(container.PG.Pool), agentDefsPkg.NewPGAudit(container.PG.Pool), log)
	customAgent := agentAgents.NewCustomAgent(agentModelResolver, agentDefsSvc, agentTools.NewMemoryRecall(contextOrchestrator), knowledgeTool, graphTool)
	agentRegistry.Register(customAgent)
	// P5.1: the flagship digest workflow's named roles — real agents, real
	// data (Researcher reads the live knowledge base; Writer/Critic use the
	// LLM; Publisher feeds the digest back into the ingestion pipeline;
	// Memory records the execution into the procedural tier).
	agentRegistry.Register(agentAgents.NewDigestResearcherAgent(container.PG))
	agentRegistry.Register(agentAgents.NewDigestWriterAgent(modelProvider))
	agentRegistry.Register(agentAgents.NewDigestCriticAgent(modelProvider))
	agentRegistry.Register(agentAgents.NewDigestPublisherAgent(services.NewConnectorContentSink(ingestionSvc)))
	agentRegistry.Register(agentAgents.NewDigestMemoryAgent(memoryEngine))
	workflowEngine := agentApp.NewWorkflowEngine(agentRepo, agentRegistry, memoryEngine)
	workflowEngine.SetMeter(meterSvc)
	// Governance is mandatory: every workflow step clears the PEP before its
	// agent runs (H1.6).
	workflowEngine.SetPolicyEnforcer(policyPEP)
	// Close the learning loop (H3.1): workflow outcomes publish events the
	// MemoryEventSubscriber turns into execution memories + pattern discovery.
	workflowEngine.SetOutcomePublisher(events.NewBusOutcomePublisher(eventBus))
	// Recover workflow runs left mid-flight by a previous crash (H2.3).
	if recovered, recErr := workflowEngine.RecoverInFlightRuns(context.Background()); recErr != nil {
		log.Warn("workflow crash recovery failed", slog.Any("error", recErr))
	} else if recovered > 0 {
		log.Info("recovered in-flight workflow runs after restart", slog.Int("count", recovered))
	}
	// Real LLM strategy evaluator with the heuristic as fallback (H3.5,
	// resolving the nil evaluator the audit flagged as DEBT-6).
	reasoningEngine := reasoningApp.NewReasoningEngine(agentRepo, reasoningApp.NewLLMStrategyEvaluator(modelProvider))
	planningEngine := planningApp.NewPlanningEngine(agentRepo)
	decisionEngine := decisionApp.NewDecisionEngine(agentRepo)
	reflectionEngine := reflectionApp.NewReflectionEngine(agentRepo, memoryEngine)
	workflowEngine.SetReflectionEngine(reflectionEngine)
	// Wire projections and trigger router (ENS subscribers) after memoryEngine exists
	return &agentRuntime{
		agentRepo: agentRepo, agentRegistry: agentRegistry, agentDefsSvc: agentDefsSvc,
		workflowEngine: workflowEngine, reasoningEngine: reasoningEngine,
		planningEngine: planningEngine, decisionEngine: decisionEngine,
		reflectionEngine: reflectionEngine, customAgent: customAgent,
	}
}
