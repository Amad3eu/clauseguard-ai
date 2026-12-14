// Package config lê o ambiente. Sem variável nenhuma, tudo roda em memória
// com o provedor mock (modo zero-config).
package config

import (
	"os"
	"strconv"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/ai"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string // vazio = store e RAG em memória
	NATSURL     string // vazio = broker em memória (e worker embutido na API)
	RedisURL    string // vazio = cache semântico em memória
	CORSOrigin  string

	LLMBaseURL string // vazio = provedor mock
	LLMAPIKey  string
	Router     ai.RouterConfig
	CacheSim   float64
}

func Load() Config {
	return Config{
		HTTPAddr:    env("HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		NATSURL:     os.Getenv("NATS_URL"),
		RedisURL:    os.Getenv("REDIS_URL"),
		CORSOrigin:  env("CORS_ORIGIN", "http://localhost:3000"),
		LLMBaseURL:  os.Getenv("LLM_BASE_URL"),
		LLMAPIKey:   os.Getenv("LLM_API_KEY"),
		Router: ai.RouterConfig{
			SpecialistModel: env("SPECIALIST_MODEL", "clause-classifier-ft"),
			ReasoningModel:  env("REASONING_MODEL", "reasoning-large"),
			// preços de referência por milhão de tokens; ajuste para o seu contrato
			SpecialistPrice: ai.Price{InputPerM: num("SPECIALIST_PRICE_IN", 0.30), OutputPerM: num("SPECIALIST_PRICE_OUT", 1.20)},
			ReasoningPrice:  ai.Price{InputPerM: num("REASONING_PRICE_IN", 5), OutputPerM: num("REASONING_PRICE_OUT", 25)},
			MinConfidence:   num("MIN_CONFIDENCE", 0.7),
		},
		CacheSim: num("CACHE_SIMILARITY", 0.97),
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func num(k string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(k), 64); err == nil {
		return v
	}
	return def
}
