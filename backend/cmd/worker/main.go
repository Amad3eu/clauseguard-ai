// Comando worker: consome a esteira do NATS JetStream. Pode subir várias
// réplicas; os consumers duráveis dividem as mensagens entre elas.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/app"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/config"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	cfg := config.Load()
	if cfg.NATSURL == "" || cfg.DatabaseURL == "" {
		slog.Error("o worker separado precisa de NATS_URL e DATABASE_URL; sem eles, rode só a api (worker embutido)")
		os.Exit(1)
	}
	p, cleanup, err := app.Build(ctx, cfg)
	defer cleanup()
	if err != nil {
		slog.Error("falha ao iniciar", "err", err)
		os.Exit(1)
	}
	if err := p.Start(ctx); err != nil {
		slog.Error("consumers", "err", err)
		os.Exit(1)
	}
	slog.Info("worker consumindo contract.>")
	<-ctx.Done()
}
