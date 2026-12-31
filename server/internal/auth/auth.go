package auth

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type ctxKey string

const (
	UserCtxKey              ctxKey = "uniworker_user"
	ClaimsCtxKey            ctxKey = "uniworker_claims"
	OriginalRequesterCtxKey ctxKey = "uniworker_original_requester"
	SubagentModeCtxKey      ctxKey = "uniworker_subagent_readonly"
)

// Principal represents an authenticated platform user or requester context.
type Principal struct {
	UserID      string `json:"userId"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"` // "admin" | "approver" | "user"
	Dept        string `json:"dept"`
	Status      string `json:"status"` // "active" | "disabled"
}

type Claims struct {
	Scope       string `json:"scope,omitempty"`
	UserID      string `json:"uid"`
	Username    string `json:"usr"`
	DisplayName string `json:"name"`
	Role        string `json:"role"`
	Dept        string `json:"dept"`
	IssuedAtMs  int64  `json:"iat_ms,omitempty"`
	jwt.RegisteredClaims
}

// ClaimsValidator optionally verifies revocation blacklist / user session invalidation against DB.
type ClaimsValidator func(ctx context.Context, claims *Claims) error

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

func IssueToken(secret string, p Principal, ttl time.Duration) (string, error) {
	return IssueScopedToken(secret, p, ttl, "")
}
func IssueScopedToken(secret string, p Principal, ttl time.Duration, scope string) (string, error) {
	now := time.Now()
	claims := Claims{Scope: scope,
		UserID:      p.UserID,
		Username:    p.Username,
		DisplayName: p.DisplayName,
		Role:        p.Role,
		Dept:        p.Dept,
		IssuedAtMs:  now.UnixMilli(),
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			Issuer:    "uniworker",
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(secret))
}

func ParseToken(secret, tokenStr string) (*Claims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, UserCtxKey, p)
}

func PrincipalFromCtx(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(UserCtxKey).(Principal)
	return p, ok
}

func WithClaims(ctx context.Context, c *Claims) context.Context {
	return context.WithValue(ctx, ClaimsCtxKey, c)
}

func ClaimsFromCtx(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(ClaimsCtxKey).(*Claims)
	return c, ok
}

// WithOriginalRequester binds the requester identity that MUST be preserved
// across HITL interrupt/resume cycles (never borrowing the approver's identity).
func WithOriginalRequester(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, OriginalRequesterCtxKey, p)
}

func OriginalRequesterFromCtx(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(OriginalRequesterCtxKey).(Principal)
	return p, ok
}

// WithSubagentReadOnly forces all delegated subagents to strip write/HITL tools.
func WithSubagentReadOnly(ctx context.Context, readOnly bool) context.Context {
	return context.WithValue(ctx, SubagentModeCtxKey, readOnly)
}

func IsSubagentReadOnly(ctx context.Context) bool {
	v, _ := ctx.Value(SubagentModeCtxKey).(bool)
	return v
}

// ExtractBearerOrEventToken extracts Bearer token (or ?token= for SSE EventSource endpoints).
func ExtractBearerOrEventToken(r *http.Request) string {
	hdr := r.Header.Get("Authorization")
	if strings.HasPrefix(hdr, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
	}
	if strings.HasSuffix(r.URL.Path, "/events") {
		if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
			return q
		}
	}
	return ""
}

// Middleware extracts Bearer token (or ?token= for SSE EventSource) if present.
// When strict==true, unauthenticated requests to protected routes receive HTTP 401.
func JWTMiddleware(secret string, strict bool) func(http.Handler) http.Handler {
	return JWTMiddlewareWithValidator(secret, strict, nil)
}

var taskRead = regexp.MustCompile(`^/api/v1/(employees|tasks(/[A-Za-z0-9_-]+(/messages)?)?)$`)
var taskRun = regexp.MustCompile(`^/api/v1/tasks(/[A-Za-z0-9_-]+/(messages|cancel))?$`)

func JWTMiddlewareWithValidator(secret string, strict bool, validator ClaimsValidator) func(http.Handler) http.Handler {
	publicPaths := map[string]bool{
		"/api/v1/auth/login":         true,
		"/api/v1/auth/sso-demo":      true,
		"/api/v1/auth/providers":     true,
		"/api/v1/auth/oidc/start":    true,
		"/api/v1/auth/oidc/callback": true,
		"/api/v1/branding":           true,
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tokenStr := ExtractBearerOrEventToken(r)
			if tokenStr != "" {
				if claims, err := ParseToken(secret, tokenStr); err == nil {
					if validator == nil || validator(r.Context(), claims) == nil {
						if claims.Scope != "" && !(r.Method == "GET" && taskRead.MatchString(r.URL.Path) || claims.Scope == "tasks.run" && r.Method == "POST" && taskRun.MatchString(r.URL.Path)) {
							http.Error(w, "超出个人令牌范围", 403)
							return
						}
						p := Principal{
							UserID:      claims.UserID,
							Username:    claims.Username,
							DisplayName: claims.DisplayName,
							Role:        claims.Role,
							Dept:        claims.Dept,
							Status:      "active",
						}
						next.ServeHTTP(w, r.WithContext(WithClaims(WithPrincipal(r.Context(), p), claims)))
						return
					}
				}
			}
			if strict && !publicPaths[r.URL.Path] {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"请先登录（未授权或登录态已过期）"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func OptionalJWTMiddleware(secret string) func(http.Handler) http.Handler {
	return JWTMiddleware(secret, false)
}
