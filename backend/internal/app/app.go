// Package app monta as dependências a partir da config. API e worker usam o
// mesmo Build: a única diferença é quem chama pipeline.Start.
package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/ai"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/broker"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/config"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/pipeline"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/rag"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/store"
)

// Build devolve a esteira e uma função que fecha as conexões.
func Build(ctx context.Context, cfg config.Config) (*pipeline.Pipeline, func(), error) {
	var closers []func()
	cleanup := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	emb := rag.HashEmbedder{}
	p := &pipeline.Pipeline{}

	if cfg.DatabaseURL != "" {
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, cleanup, fmt.Errorf("postgres: %w", err)
		}
		closers = append(closers, pool.Close)
		if err := pool.Ping(ctx); err != nil {
			return nil, cleanup, fmt.Errorf("postgres: %w", err)
		}
		idx := rag.NewPgIndex(pool, emb)
		if err := idx.Seed(ctx, rag.Policies); err != nil {
			return nil, cleanup, fmt.Errorf("seed das políticas: %w", err)
		}
		p.Store, p.Retriever = store.NewPostgres(pool), idx
		slog.Info("store e RAG no Postgres (pgvector + FTS)")
	} else {
		p.Store, p.Retriever = store.NewMemory(), rag.NewMemoryIndex(emb, rag.Policies)
		slog.Info("store e RAG em memória (sem DATABASE_URL)")
	}

	if cfg.NATSURL != "" {
		nb, err := broker.NewNATS(ctx, cfg.NATSURL)
		if err != nil {
			return nil, cleanup, err
		}
		closers = append(closers, nb.Close)
		p.Broker = nb
		slog.Info("broker NATS JetStream", "url", cfg.NATSURL)
	} else {
		p.Broker = broker.NewMemory()
		slog.Info("broker em memória (sem NATS_URL)")
	}

	var cache ai.SemanticCache = ai.NewMemoryCache(cfg.CacheSim)
	if cfg.RedisURL != "" {
		opt, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			return nil, cleanup, fmt.Errorf("redis: %w", err)
		}
		rdb := redis.NewClient(opt)
		closers = append(closers, func() { _ = rdb.Close() })
		cache = ai.NewRedisCache(rdb, cfg.CacheSim)
		slog.Info("cache semântico no Redis")
	}

	var provider ai.Provider = ai.NewMockProvider(cfg.Router.ReasoningModel)
	if cfg.LLMBaseURL != "" {
		provider = ai.NewOpenAIProvider(cfg.LLMBaseURL, cfg.LLMAPIKey)
		slog.Info("provedor compatível com OpenAI", "base_url", cfg.LLMBaseURL)
	} else {
		slog.Info("provedor mock (sem LLM_BASE_URL)")
	}
	p.Router = ai.NewRouter(cfg.Router, provider, cache, emb)
	return p, cleanup, nil
}
