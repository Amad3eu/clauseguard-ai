package broker

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Memory roda tudo num processo só. Sem persistência: se o processo cai, a
// fila se perde. Serve para avaliação e testes, não para produção.
type Memory struct {
	mu        sync.RWMutex
	queues    map[string]chan []byte
	listeners map[int]listener
	nextID    int
	wg        sync.WaitGroup
	// RetryDelay é curto nos testes e 1 s no uso normal.
	RetryDelay time.Duration
}

type listener struct {
	subject string
	fn      func([]byte)
}

func NewMemory() *Memory {
	return &Memory{queues: map[string]chan []byte{}, listeners: map[int]listener{}, RetryDelay: time.Second}
}

func (m *Memory) queue(subject string) chan []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.queues[subject]
	if !ok {
		q = make(chan []byte, 1024)
		m.queues[subject] = q
	}
	return q
}

func (m *Memory) Publish(ctx context.Context, subject string, data []byte) error {
	select {
	case m.queue(subject) <- data:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Consume abre 4 goroutines por subject, como 4 réplicas de worker.
func (m *Memory) Consume(ctx context.Context, subject, durable string, h Handler) error {
	q := m.queue(subject)
	for range 4 {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case data := <-q:
					m.deliver(ctx, subject, durable, data, h)
				}
			}
		}()
	}
	return nil
}

func (m *Memory) deliver(ctx context.Context, subject, durable string, data []byte, h Handler) {
	for attempt := 1; attempt <= MaxDeliver; attempt++ {
		err := h(ctx, data)
		if err == nil {
			return
		}
		slog.Warn("reentrega", "subject", subject, "consumer", durable, "attempt", attempt, "err", err)
		select {
		case <-time.After(m.RetryDelay):
		case <-ctx.Done():
			return
		}
	}
	slog.Error("mensagem descartada após MaxDeliver", "subject", subject, "consumer", durable)
}

func (m *Memory) Notify(subject string, data []byte) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, l := range m.listeners {
		if matches(l.subject, subject) {
			l.fn(data)
		}
	}
	return nil
}

func (m *Memory) Listen(subject string, fn func([]byte)) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextID
	m.nextID++
	m.listeners[id] = listener{subject, fn}
	return func() {
		m.mu.Lock()
		delete(m.listeners, id)
		m.mu.Unlock()
	}, nil
}

func (m *Memory) Close() {}

// matches segue a regra de wildcard do NATS: "*" é um token, ">" é o resto.
func matches(pattern, subject string) bool {
	p, s := strings.Split(pattern, "."), strings.Split(subject, ".")
	for i, tok := range p {
		if tok == ">" {
			return len(s) > i
		}
		if i >= len(s) || (tok != "*" && tok != s[i]) {
			return false
		}
	}
	return len(p) == len(s)
}
