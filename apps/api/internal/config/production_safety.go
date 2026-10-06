package config

import (
	"errors"
	"fmt"
	"strings"
)

// Production fail-fast rules. In production every rule is fatal; anywhere
// else a broken rule is returned as a warning so development keeps booting
// (docker-compose connects as the postgres superuser with RLS off).

// DevAppRolePassword is the dev-only password migration 023 gave the
// brainers_app role. Migration 088 clears it on databases still using it; a
// production config that still carries it is refused.
const DevAppRolePassword = "brainers_app_dev"

// IsProduction reports whether env names a production deployment.
func IsProduction(env string) bool {
	return strings.EqualFold(strings.TrimSpace(env), "production")
}

// checkProductionSafety covers the rules decidable from configuration alone:
// Row-Level Security must be enforced, connector/provider credentials must be
// encrypted at rest, and the database password must not be the dev default.
func checkProductionSafety(env string, rlsEnforce bool, credentialKey, dbUser, dbPassword string) ([]string, error) {
	var problems []string
	if !rlsEnforce {
		problems = append(problems, "DB_RLS_ENFORCE is not true: Postgres Row-Level Security is not engaged, so tenant isolation rests on application WHERE clauses alone")
	}
	if strings.TrimSpace(credentialKey) == "" {
		problems = append(problems, "CREDENTIAL_ENCRYPTION_KEY is not set: provider API keys cannot be stored and connector credentials are stored UNENCRYPTED")
	}
	if dbPassword == DevAppRolePassword {
		problems = append(problems, fmt.Sprintf("DB_PASSWORD for %q is the published dev default from migration 023; set a real password (ALTER ROLE ... PASSWORD) and supply it via the secret", dbUser))
	}
	if len(problems) == 0 {
		return nil, nil
	}
	if IsProduction(env) {
		return nil, fmt.Errorf("refusing to start with APP_ENV=production: %s", strings.Join(problems, "; "))
	}
	return problems, nil
}

// ErrUnsafeDBRole is returned when production connects as a role that
// bypasses Row-Level Security.
var ErrUnsafeDBRole = errors.New("unsafe database role")

// CheckDBRole applies the rule that needs a live connection: the role the
// API connects as (current_user) must not be a superuser and must not hold
// BYPASSRLS, either of which silently disables every tenant policy. Fatal in
// production; a warning string otherwise ("" when the role is safe).
func CheckDBRole(env, role string, superuser, bypassRLS bool) (string, error) {
	var why []string
	if superuser {
		why = append(why, "is a superuser")
	}
	if bypassRLS {
		why = append(why, "has BYPASSRLS")
	}
	if len(why) == 0 {
		return "", nil
	}
	msg := fmt.Sprintf("database role %q %s, so Row-Level Security policies do not apply; connect as the non-superuser brainers_app role", role, strings.Join(why, " and "))
	if IsProduction(env) {
		return "", fmt.Errorf("%w: refusing to start with APP_ENV=production: %s", ErrUnsafeDBRole, msg)
	}
	return msg, nil
}
