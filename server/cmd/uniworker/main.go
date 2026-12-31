package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"uniworker/internal/auth"
	"uniworker/internal/channel"
	"uniworker/internal/config"
	"uniworker/internal/daemonws"
	"uniworker/internal/db"
	"uniworker/internal/handler"
	"uniworker/internal/runtime"
	"uniworker/internal/scheduler"
)

//go:embed all:webdist
var embeddedWeb embed.FS

func main() {
	cfg := config.Load()
	cfg.AuthStrict = true
	cfg.AllowDemoSSO = false
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	// Fail-closed JWT secret enforcement in strict/public mode
	if cfg.AuthStrict {
		weakSecrets := map[string]bool{
			"change-me-in-env":                          true,
			"uniworker-dev-secret-change-in-production": true,
		}
		if len(cfg.JWTSecret) < 32 || weakSecrets[cfg.JWTSecret] {
			slog.Error("refusing to start with weak UNIWORKER_JWT_SECRET in strict mode (must be >= 32 chars and not a placeholder)")
			os.Exit(1)
		}
	}

	store, err := db.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		slog.Error("open database failed", "driver", cfg.DBDriver, "err", err)
		os.Exit(1)
	}
	defer store.Close()
	secretMaterial := cfg.SecretKey
	if secretMaterial == "" {
		secretMaterial = cfg.JWTSecret
		slog.Warn("UNIWORKER_SECRET_KEY not set; API keys are encrypted with a key derived from UNIWORKER_JWT_SECRET (rotating it will require re-entering keys)")
	}
	store.SetSecretKey(secretMaterial)

	ctx := context.Background()
	if err := store.Bootstrap(ctx, cfg.AdminPassword); err != nil {
		slog.Error("bootstrap failed", "err", err)
		os.Exit(1)
	}
	if n, err := store.MigrateSecrets(ctx); err != nil {
		slog.Error("encrypting stored secrets failed", "err", err)
		os.Exit(1)
	} else if n > 0 {
		slog.Info("encrypted legacy plaintext secrets", "count", n)
	}
	if err := store.BackfillIdentities(ctx, store.DefaultWorkspace(ctx)); err != nil {
		slog.Warn("identity backfill warning", "err", err)
	}
	if err := store.BackfillRBAC(ctx); err != nil {
		slog.Warn("rbac backfill warning", "err", err)
	}
	if db.IdentityRefsEnabled() {
		if err := store.RewriteGrantsToUIDs(ctx); err != nil {
			slog.Warn("identity refs rewrite warning", "err", err)
		}
	}
	bus := runtime.NewEventBus()
	engine := runtime.NewEngine(cfg, store, bus)
	imRouter := channel.NewRouter(store, engine)
	daemonHub := daemonws.NewHub(store)
	if err := daemonHub.EnsureServerIdentity(ctx); err != nil {
		slog.Warn("server identity init warning", "err", err)
	}
	daemonHub.SetEventHook(func(ev string, data any) {
		bus.Publish(runtime.SSEEvent{Type: ev, TaskID: "*", Data: data})
	})
	engine.SetEdgeMCPCaller(daemonEdgeAdapter{hub: daemonHub})
	imCtx, stopIM := context.WithCancel(ctx)
	defer stopIM()
	imRouter.Start(imCtx, os.Getenv("UNIWORKER_IM_BRIDGE"))
	sched := scheduler.New(store, engine)
	if err := sched.Start(ctx); err != nil {
		slog.Warn("scheduler start warning", "err", err)
	}
	defer sched.Stop()

	subFS, err := fs.Sub(embeddedWeb, "webdist")
	if err != nil {
		slog.Warn("embedded webdist missing", "err", err)
	}

	srv := &handler.Server{
		Cfg:      cfg,
		Store:    store,
		Engine:   engine,
		Bus:      bus,
		IMRouter: imRouter,
		Daemon:   daemonHub,
		WebFS:    subFS,
	}

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("UniWorker Go+Eino server listening", "addr", cfg.Addr, "driver", cfg.DBDriver, "engine", "cloudwego/eino@v0.9.24")
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	slog.Info("shutting down gracefully...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutCtx)
}

type daemonEdgeAdapter struct {
	hub *daemonws.Hub
}

func (a daemonEdgeAdapter) ListEdgeTools(ctx context.Context, requester auth.Principal) []runtime.EdgeMCPToolInfo {
	descs := a.hub.ListAccessibleMCPTools(ctx, requester)
	out := make([]runtime.EdgeMCPToolInfo, 0, len(descs))
	for _, d := range descs {
		out = append(out, runtime.EdgeMCPToolInfo{
			RunnerID:    d.RunnerID,
			RunnerName:  d.RunnerName,
			NetworkZone: d.NetworkZone,
			MCPName:     d.MCPName,
			ToolName:    d.ToolName,
			FullName:    d.FullName,
			Description: d.Description,
			InputSchema: d.InputSchema,
			ReadOnly:    d.ReadOnly,
			RequireHITL: d.Policies.RequireHITL,
		})
	}
	return out
}

func (a daemonEdgeAdapter) CallEdgeTool(ctx context.Context, requester auth.Principal, runnerID, mcpName, toolName string, args map[string]any) (string, error) {
	res, err := a.hub.CallMCP(ctx, requester, runnerID, mcpName, toolName, args)
	if err != nil {
		return "", err
	}
	if !res.OK {
		return "", errors.New(res.Error)
	}
	return res.Content, nil
}
