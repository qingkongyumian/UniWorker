package config

import (
	"os"
	"strconv"
	"strings"
)

// Config holds runtime configuration for UniWorker server.
type Config struct {
	Addr                    string
	DBDriver                string // "sqlite" or "postgres"
	DBDSN                   string
	JWTSecret               string
	SecretKey               string // UNIWORKER_SECRET_KEY: encrypts API keys at rest (falls back to JWT secret)
	EmployeesDir            string
	SkillsDir               string
	AgentSandboxRoots       []string // 服务端 Agent 沙箱目录白名单根
	LLMBaseURL              string
	LLMAPIKey               string
	LLMDefaultModel         string
	ApprovalTTLSeconds      int
	ApprovalPendingLimit    int
	CheckpointRetentionDays int
	PublicURL               string
	AuthStrict              bool
	AllowDemoSSO            bool
	AdminPassword           string
	SeedDemoPasswords       bool
	CORSAllowedOrigins      []string
	AllowPrivateProbe       bool
	BackupDir               string
	BackupCron              string
	BackupRetainCount       int
	OIDCIssuer              string
	OIDCClientID            string
	OIDCClientSecret        string
	OIDCRedirectURL         string
}

func Load() *Config {
	driver := strings.ToLower(env("UNIWORKER_DB_DRIVER", "sqlite"))
	defaultDSN := "./data/uniworker.db"
	if driver == "postgres" {
		defaultDSN = "postgres://uniworker@127.0.0.1:5432/uniworker?sslmode=disable"
	}
	authStrict := envBool("UNIWORKER_AUTH_STRICT", false)
	var corsOrigins []string
	if raw := env("UNIWORKER_CORS_ORIGINS", ""); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if s := strings.TrimSpace(part); s != "" {
				corsOrigins = append(corsOrigins, strings.TrimRight(s, "/"))
			}
		}
	}
	return &Config{
		Addr:                    env("UNIWORKER_ADDR", ":8080"),
		DBDriver:                driver,
		DBDSN:                   env("UNIWORKER_DB_DSN", defaultDSN),
		JWTSecret:               env("UNIWORKER_JWT_SECRET", "uniworker-dev-secret-change-in-production"),
		EmployeesDir:            env("UNIWORKER_EMPLOYEES_DIR", "../employees"),
		SkillsDir:               env("UNIWORKER_SKILLS_DIR", "../skills"),
		AgentSandboxRoots:       splitRoots(env("UNIWORKER_AGENT_SANDBOX_ROOTS", "")),
		LLMBaseURL:              env("UNIWORKER_LLM_BASE_URL", ""),
		LLMAPIKey:               env("UNIWORKER_LLM_API_KEY", ""),
		SecretKey:               env("UNIWORKER_SECRET_KEY", ""),
		LLMDefaultModel:         env("UNIWORKER_LLM_DEFAULT_MODEL", ""),
		ApprovalTTLSeconds:      envInt("UNIWORKER_APPROVAL_TTL_SECONDS", 86400),
		ApprovalPendingLimit:    envInt("UNIWORKER_APPROVAL_PENDING_LIMIT", 100),
		CheckpointRetentionDays: envInt("UNIWORKER_CHECKPOINT_RETENTION_DAYS", 14),
		PublicURL:               env("UNIWORKER_PUBLIC_URL", "http://127.0.0.1:8080"),
		AuthStrict:              authStrict,
		AllowDemoSSO:            envBool("UNIWORKER_ALLOW_DEMO_SSO", !authStrict),
		AdminPassword:           env("UNIWORKER_ADMIN_PASSWORD", ""),
		SeedDemoPasswords:       envBool("UNIWORKER_SEED_DEMO_PASSWORDS", !authStrict),
		CORSAllowedOrigins:      corsOrigins,
		AllowPrivateProbe:       envBool("UNIWORKER_ALLOW_PRIVATE_PROBE", false),
		BackupDir:               env("UNIWORKER_BACKUP_DIR", "./data/backups"),
		BackupCron:              env("UNIWORKER_BACKUP_CRON", "0 3 * * *"),
		BackupRetainCount:       envInt("UNIWORKER_BACKUP_RETAIN", 14),
		OIDCIssuer:              strings.TrimRight(env("UNIWORKER_OIDC_ISSUER", ""), "/"),
		OIDCClientID:            env("UNIWORKER_OIDC_CLIENT_ID", ""),
		OIDCClientSecret:        env("UNIWORKER_OIDC_CLIENT_SECRET", ""),
		OIDCRedirectURL:         env("UNIWORKER_OIDC_REDIRECT_URL", ""),
	}
}

func splitRoots(raw string) []string {
	out := []string{}
	for _, part := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "true" || v == "1" || v == "yes"
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
