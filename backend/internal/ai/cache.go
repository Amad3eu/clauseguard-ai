package ai

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/redis/go-redis/v9"
)

// SemanticCache devolve um veredito já pago quando chega uma cláusula quase
// igual (cosseno ≥ limiar). Cláusula de modelo se repete muito entre contratos.
type SemanticCache interface {
	Get(ctx context.Context, vec []float32) (Verdict, bool)
	Put(ctx context.Context, vec []float32, v Verdict)
}

type cacheEntry struct {
	Vec     []float32 `json:"vec"`
	Verdict Verdict   `json:"verdict"`
}

func similar(a, b []float32, threshold float64) bool {
	var dot float64
	for i := range a {
		dot += float64(a[i] * b[i])
	}
	return dot >= threshold
}

type MemoryCache struct {
	mu        sync.RWMutex
	entries   []cacheEntry
	Threshold float64
}

func NewMemoryCache(threshold float64) *MemoryCache { return &MemoryCache{Threshold: threshold} }

func (c *MemoryCache) Get(_ context.Context, vec []float32) (Verdict, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, e := range c.entries {
		if similar(vec, e.Vec, c.Threshold) {
			return e.Verdict, true
		}
	}
	return Verdict{}, false
}

func (c *MemoryCache) Put(_ context.Context, vec []float32, v Verdict) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = append(c.entries, cacheEntry{vec, v})
}

// RedisCache divide o cache entre os workers.
// shortcut: varre a lista inteira (até cacheMax itens); acima disso, usar índice vetorial do Redis Stack.
type RedisCache struct {
	rdb       *redis.Client
	Threshold float64
}

const (
	cacheKey = "clauseguard:semantic-cache"
	cacheMax = 2000
)

func NewRedisCache(rdb *redis.Client, threshold float64) *RedisCache {
	return &RedisCache{rdb: rdb, Threshold: threshold}
}

func (c *RedisCache) Get(ctx context.Context, vec []float32) (Verdict, bool) {
	raw, err := c.rdb.LRange(ctx, cacheKey, 0, -1).Result()
	if err != nil {
		return Verdict{}, false // cache fora do ar vira só cache miss
	}
	for _, r := range raw {
		var e cacheEntry
		if json.Unmarshal([]byte(r), &e) == nil && similar(vec, e.Vec, c.Threshold) {
			return e.Verdict, true
		}
	}
	return Verdict{}, false
}

func (c *RedisCache) Put(ctx context.Context, vec []float32, v Verdict) {
	b, _ := json.Marshal(cacheEntry{vec, v})
	c.rdb.LPush(ctx, cacheKey, b)
	c.rdb.LTrim(ctx, cacheKey, 0, cacheMax-1)
}
