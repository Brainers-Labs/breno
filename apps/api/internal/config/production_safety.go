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
const DevAppRolePassword = "brainers_app_dev" // #nosec G101 -- documented dev-only password; production config refuses it

// DevNeo4jPassword is the password docker-compose.yml and config.go fall back
// to when NEO4J_PASSWORD is unset. It is in the repository, so a production
// graph reachable with it is reachable by anyone who has read the repository.
const DevNeo4jPassword = "company_brain_pass"

// IsProduction reports whether env names a production deployment.
func IsProduction(env string) bool {
	return strings.EqualFold(strings.TrimSpace(env), "production")
}

// safetyInputs is what the configuration-only rules inspect. It is a struct
// rather than a parameter list because two of the fields are passwords in a
// row, and transposing them is a mistake the compiler would not catch.
type safetyInputs struct {
	Env        string
	RLSEnforce bool
	// CredentialKey is CREDENTIAL_ENCRYPTION_KEY (one key, version 1) and
	// CredentialKeys is CREDENTIAL_ENCRYPTION_KEYS (the rotation list). They
	// are kept apart because a single key is allowed to contain a colon, and
	// only the list form has a syntax to be malformed about. The precedence
	// between them is security.NewCipherFromEnv's: the list wins.
	CredentialKey  string
	CredentialKeys string
	DBUser         string
	DBPassword     string
	Neo4jPassword  string
	// JWTSecret is checked only for placeholders. An empty or short one is
	// refused where it is used (security.NewJWTProvider), which is the check
	// that knows what the signing key has to be.
	JWTSecret string
}

// placeholders are the values this repository ships in its own templates —
// infra/k8s/secret.example.yaml (`REPLACE_ME`), .env.example (`change-me`) —
// and the handful of obvious stand-ins. A deployment that never edited the
// sample secret boots with a key that is in the repository, which is the same
// as having no key at all except that it also passes the "is it set" check.
var placeholders = map[string]bool{
	"replace_me":       true,
	"replace-me":       true,
	"replaceme":        true,
	"change_me":        true,
	"change-me":        true,
	"changeme":         true,
	"your-key-here":    true,
	"your-key":         true,
	"secret":           true,
	"password":         true,
	"todo":             true,
	"xxx":              true,
	DevNeo4jPassword:   true,
	DevAppRolePassword: true,
}

// isPlaceholder reports whether a configured secret is one this repository
// publishes. The substring test catches the templates that are a whole
// instruction rather than a bare token — JWT_SECRET ships as
// "REPLACE_ME_generate_with_openssl_rand_base64_48", which is long enough to
// pass any length check and is a value anyone can read here.
func isPlaceholder(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return placeholders[v] || strings.Contains(v, "replace_me") || strings.Contains(v, "replace-me")
}

// placeholderKeyProblem describes a key that is still the sample value. It
// names the version when there is more than one key, because "the key is
// REPLACE_ME" and "the key at version 2 is REPLACE_ME" are different amounts of
// work to fix.
func placeholderKeyProblem(key string, version uint8, total int) string {
	where := "CREDENTIAL_ENCRYPTION_KEY"
	if total > 1 {
		where = fmt.Sprintf("%s at version %d", "CREDENTIAL_ENCRYPTION_KEYS", version)
	}
	return fmt.Sprintf("%s is the placeholder %q from the repository's example configuration; every credential it protects is readable by anyone who has read the repository", where, key)
}

// credentialKeyListProblems checks the rotation list. The parsing is a
// deliberate second copy of security.ParseKeyList: config is loaded before the
// cipher is built, and a key material too malformed for the cipher to accept is
// exactly the case this has to name.
func credentialKeyListProblems(configured string) []string {
	var entries []keyVersion
	for _, part := range strings.Split(configured, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		verStr, key, ok := strings.Cut(part, ":")
		if !ok {
			return []string{fmt.Sprintf("CREDENTIAL_ENCRYPTION_KEYS has an entry (%q) that is not in version:key form; the format is a comma-separated list, newest key first", part)}
		}
		var v int
		if _, err := fmt.Sscanf(strings.TrimSpace(verStr), "%d", &v); err != nil || v < 1 || v > 255 {
			return []string{fmt.Sprintf("CREDENTIAL_ENCRYPTION_KEYS has an entry (%q) whose version is not a number in 1..255", part)}
		}
		entries = append(entries, keyVersion{version: uint8(v), key: key})
	}
	if len(entries) == 0 {
		// Non-empty but nothing in it (e.g. ",") — NewKeyring refuses this, so
		// say it here rather than let it surface as a startup crash.
		return []string{"CREDENTIAL_ENCRYPTION_KEYS is set but names no keys; remove it or supply version:key entries"}
	}
	var problems []string
	for _, e := range entries {
		if isPlaceholder(e.key) {
			problems = append(problems, placeholderKeyProblem(e.key, e.version, len(entries)))
		}
	}
	return problems
}

type keyVersion struct {
	version uint8
	key     string
}

// checkProductionSafety covers the rules decidable from configuration alone:
// Row-Level Security must be enforced, credential and graph secrets must not
// be defaults this repository publishes, and connector/provider credentials
// must be encrypted at rest.
func checkProductionSafety(in safetyInputs) ([]string, error) {
	var problems []string
	if !in.RLSEnforce {
		problems = append(problems, "DB_RLS_ENFORCE is not true: Postgres Row-Level Security is not engaged, so tenant isolation rests on application WHERE clauses alone")
	}
	switch key, list := strings.TrimSpace(in.CredentialKey), strings.TrimSpace(in.CredentialKeys); {
	case list != "":
		problems = append(problems, credentialKeyListProblems(list)...)
	case key == "":
		problems = append(problems, "CREDENTIAL_ENCRYPTION_KEY is not set: provider API keys cannot be stored and connector credentials are stored UNENCRYPTED")
	case isPlaceholder(key):
		problems = append(problems, placeholderKeyProblem(key, 1, 1))
	}
	if in.DBPassword == DevAppRolePassword {
		problems = append(problems, fmt.Sprintf("DB_PASSWORD for %q is the published dev default from migration 023; set a real password (ALTER ROLE ... PASSWORD) and supply it via the secret", in.DBUser))
	}
	if p := strings.TrimSpace(in.Neo4jPassword); p == "" || p == DevNeo4jPassword || isPlaceholder(p) {
		problems = append(problems, "NEO4J_PASSWORD is not set to a real password (empty, the docker-compose default, or a placeholder from the example secret): the graph is reachable with a value published in this repository")
	}
	if strings.TrimSpace(in.JWTSecret) != "" && isPlaceholder(in.JWTSecret) {
		problems = append(problems, "JWT_SECRET is still the placeholder from the example secret: it is long enough to pass the length check, and anyone who has read this repository can mint a valid session token with it")
	}
	if len(problems) == 0 {
		return nil, nil
	}
	if IsProduction(in.Env) {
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
