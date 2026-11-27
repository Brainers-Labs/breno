package bootstrap

import (
	"context"
	"log/slog"
	"time"

	actionsPkg "company-brain/api/internal/actions"
	agentApp "company-brain/api/internal/agent/application"
	notificationsApp "company-brain/api/internal/application/notifications"
	"company-brain/api/internal/application/services"
	approvalsPkg "company-brain/api/internal/approvals"
	connInfra "company-brain/api/internal/connector/infrastructure"
	bridgePkg "company-brain/api/internal/contextbridge"
	labelsPkg "company-brain/api/internal/governance/labels"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	dochttp "company-brain/api/internal/interfaces/http"
	mcpTools "company-brain/api/internal/interfaces/mcp/tools"
	mcpcapturePkg "company-brain/api/internal/mcpcapture"
	workspacePkg "company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

type workspaceApprovals struct {
	workspaceSvc     *workspacePkg.Service
	workspaceHandler *workspacePkg.Handler
	labelsHandler    *labelsPkg.Handler
	bridgeHandler    *bridgePkg.Handler
	approvalSvc      *approvalsPkg.Service
	approvalsHandler *approvalsPkg.Handler
	actionsSvc       *actionsPkg.Service
	actionsHandler   *actionsPkg.Handler
	mcpCaptureSvc    *mcpcapturePkg.Service
	listWorkspaces   func(context.Context) ([]uuid.UUID, error)
}

func initWorkspaceApprovals(container *Container, log *slog.Logger, workerCtx context.Context, documentHandler *dochttp.DocumentHandler, workflowEngine *agentApp.WorkflowEngine, memoryEngine *memoryApp.MemoryEngine, connectorRepo *connInfra.PostgresConnectorRepository, notificationsSvc *notificationsApp.Service, ingestionSvc *services.DocumentIngestionService) *workspaceApprovals {
	workspaceSvc := workspacePkg.NewService(container.PG)
	workspaceHandler := workspacePkg.NewHandler(workspaceSvc)

	// Phase 3: Sensitivity-label governance — thin wiring via labels/wire.go
	labelSvc, labelEnforcer := labelsPkg.Wire(container.PG, log)
	labelsHandler := labelsPkg.NewHandler(labelSvc)
	documentHandler.SetLabelEnforcer(labelEnforcer)

	// Phase 4: Context Bridge — deliberate consented per-request cross-workspace (arch §5)
	_, bridgeHandler := bridgePkg.Wire(container.PG, workspaceSvc, labelEnforcer, memoryEngine, log)

	// Governed agents & one approval system (ADR-013): actionpolicy decides,
	// approvals gate, actions execute. Actions and workflow approval steps
	// both register as approval subjects.
	approvalSvc := approvalsPkg.NewService(approvalsPkg.NewPGRepository(container.PG.Pool), approvalsPkg.NewPGAudit(container.PG.Pool), log)
	approvalsHandler := approvalsPkg.NewHandler(approvalSvc)
	workflowEngine.SetApprovals(approvalSvc)
	approvalSvc.Handle(approvalsPkg.SubjectWorkflowStep, workflowEngine)

	// listWorkspaces feeds the per-workspace background loops (approval
	// sweeper, routines, integration maintenance).
	listWorkspaces := func(ctx context.Context) ([]uuid.UUID, error) {
		rows, err := container.PG.Pool.Query(ctx, `SELECT id FROM organizations WHERE deleted_at IS NULL`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var ids []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	}
	go approvalSvc.RunSweeper(workerCtx, listWorkspaces, time.Minute)

	// Actions capability layer — gated write-back (vision §6.5, arch §6)
	actionsSvc, actionsHandler := actionsPkg.Wire(container.PG, workspaceSvc, labelEnforcer, approvalSvc, connectorRepo, notificationsSvc, log)

	// MCP capture drafts — the two-phase gate for knowledge a connected model
	// proposes over MCP: capture_note files a draft + an approval
	// (subject mcp_capture), and knowledge is created only by
	// capture_confirm from the same session or a member deciding the
	// approval on the web. Registered as an approval subject, so the web
	// inbox mirrors the in-chat gate (proposals/connect-ai-integration-closure.md).
	mcpCaptureSvc := mcpcapturePkg.NewService(mcpcapturePkg.NewPGRepository(container.PG.Pool),
		ingestionSvc, mcpTools.MemberRoleFromDB(container.PG.Pool), approvalSvc, log)
	approvalSvc.Handle(approvalsPkg.SubjectMcpCapture, mcpCaptureSvc)
	return &workspaceApprovals{
		workspaceSvc: workspaceSvc, workspaceHandler: workspaceHandler,
		labelsHandler: labelsHandler, bridgeHandler: bridgeHandler,
		approvalSvc: approvalSvc, approvalsHandler: approvalsHandler,
		actionsSvc: actionsSvc, actionsHandler: actionsHandler,
		mcpCaptureSvc: mcpCaptureSvc, listWorkspaces: listWorkspaces,
	}
}
