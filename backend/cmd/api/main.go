// Comando api: HTTP + SSE. Sem NATS_URL, roda a esteira no mesmo processo
// (modo zero-config); com NATS_URL, só publica e quem processa é o worker.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/app"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/config"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/httpapi"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	cfg := config.Load()

	p, cleanup, err := app.Build(ctx, cfg)
	defer cleanup()
	if err != nil {
		slog.Error("falha ao iniciar", "err", err)
		os.Exit(1)
	}
	if cfg.NATSURL == "" {
		// broker em memória não atravessa processos: o worker roda aqui dentro
		if err := p.Start(ctx); err != nil {
			slog.Error("worker embutido", "err", err)
			os.Exit(1)
		}
		slog.Info("worker embutido na API (modo zero-config)")
	} else if cfg.DatabaseURL == "" {
		slog.Error("com NATS_URL a API e o worker são processos separados e precisam de DATABASE_URL para dividir o estado")
		os.Exit(1)
	}

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: (&httpapi.API{P: p, CORSOrigin: cfg.CORSOrigin}).Routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("api no ar", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("http", "err", err)
		os.Exit(1)
	}
}
