package bootstrap

import (
	"context"
	"log/slog"

	policyAdmin "company-brain/api/internal/intelligence/policy/administration"
	policyDecision "company-brain/api/internal/intelligence/policy/decision"
	policyEnforcement "company-brain/api/internal/intelligence/policy/enforcement"
	policyHttp "company-brain/api/internal/intelligence/policy/interfaces/http"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/plugin/manager"
)

type opsSubsystem struct {
	pluginMgr     *manager.PluginManager
	pluginHandler *dochttp.PluginHandler
	policyPEP     *policyEnforcement.PolicyEnforcementPoint
	policyHandler *policyHttp.PolicyHandler
}

func initOpsSubsystem(container *Container, log *slog.Logger) *opsSubsystem {
	// Initialize Plugin and Extension Subsystem
	pluginMgr := manager.NewPluginManager(log)
	if err := pluginMgr.Start(context.Background()); err != nil {
		log.Error("Failed to start plugin manager", slog.String("error", err.Error()))
	}
	pluginHandler := dochttp.NewPluginHandler(pluginMgr)

	// Initialize Enterprise Governance & Policy Engine Subsystem
	policyPAP := policyAdmin.NewPAP(container.PG.Pool)
	policyPDP := policyDecision.NewPDP()
	policyPEP := policyEnforcement.NewPEP(policyPAP, policyPDP, container.PG.Pool)
	policyHandler := policyHttp.NewPolicyHandler(policyPAP)

	// Feed the graph health score's decision_confidence and compliance_rate
	// sub-metrics from their real sources (trust engine + governance) now that
	// both exist. twinSvc is a pointer already held by the graph handler, so
	return &opsSubsystem{
		pluginMgr: pluginMgr, pluginHandler: pluginHandler,
		policyPEP: policyPEP, policyHandler: policyHandler,
	}
}
