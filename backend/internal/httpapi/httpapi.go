// Package httpapi expõe a esteira em HTTP e o progresso em Server-Sent Events.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/governance"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/pipeline"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/store"
)

// MaxUpload limita o documento: texto de contrato passa longe de 1 MB.
const MaxUpload = 1 << 20

type API struct {
	P          *pipeline.Pipeline
	CORSOrigin string
}

func (a *API) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer, a.cors)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	r.Route("/api", func(r chi.Router) {
		r.Post("/contracts", a.submit)
		r.Get("/contracts", a.list)
		r.Get("/contracts/{id}", a.get)
		r.Get("/contracts/{id}/events", a.events)
		r.Get("/contracts/{id}/audit", a.audit)
		r.Post("/contracts/{id}/decision", a.decide)
		r.Get("/metrics", a.metrics)
	})
	return r
}

func (a *API) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", a.CORSOrigin)
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// submit aceita JSON {title, text} ou multipart com um arquivo .txt em "file".
func (a *API) submit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxUpload)
	var title, text string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeErr(w, 400, "envie o arquivo no campo file")
			return
		}
		defer f.Close()
		if !strings.HasSuffix(strings.ToLower(hdr.Filename), ".txt") {
			// shortcut: só .txt; PDF e DOCX pediriam um extrator (ex.: Apache Tika) antes desta etapa.
			writeErr(w, 415, "por enquanto só arquivos .txt")
			return
		}
		b, err := io.ReadAll(f)
		if err != nil {
			writeErr(w, 413, "arquivo acima de 1 MB")
			return
		}
		title, text = r.FormValue("title"), string(b)
		if title == "" {
			title = hdr.Filename
		}
	} else {
		var in struct{ Title, Text string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, 400, "JSON inválido ou acima de 1 MB")
			return
		}
		title, text = in.Title, in.Text
	}
	title, text = strings.TrimSpace(title), strings.TrimSpace(text)
	if len(text) < 50 {
		writeErr(w, 422, "texto do contrato vazio ou curto demais")
		return
	}
	if title == "" {
		title = "Documento sem título"
	}
	c, err := a.P.Submit(r.Context(), title, text)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": c.ID, "status": string(c.Status)})
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	cs, err := a.P.Store.ListContracts(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if cs == nil {
		cs = []domain.Contract{}
	}
	writeJSON(w, 200, cs)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	c, err := a.P.Store.GetContract(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, err.Error())
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, c)
}

// events manda o histórico e depois o ao vivo. Assina antes de ler o histórico
// para não perder o que chegar no meio; o Seq descarta o que vier repetido.
func (a *API) events(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "streaming não suportado")
		return
	}
	if _, err := a.P.Store.GetContract(r.Context(), id); err != nil {
		writeErr(w, 404, "contrato não encontrado")
		return
	}

	live := make(chan []byte, 64)
	stop, err := a.P.Broker.Listen(domain.SubjectProgress+"."+id, func(data []byte) {
		select {
		case live <- data:
		default: // cliente lento perde evento ao vivo, mas recupera tudo ao reconectar
		}
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer stop()

	// Last-Event-ID é o que o EventSource manda sozinho ao reconectar
	var last int64
	fmt.Sscan(r.Header.Get("Last-Event-ID"), &last)
	history, err := a.P.Store.Events(r.Context(), id, last)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // proxy nginx não segura o stream
	send := func(e domain.Event) {
		if e.Seq <= last {
			return
		}
		last = e.Seq
		data, _ := json.Marshal(e)
		fmt.Fprintf(w, "id: %d\nevent: progress\ndata: %s\n\n", e.Seq, data)
		flusher.Flush()
	}
	for _, e := range history {
		send(e)
	}
	flusher.Flush()

	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case data := <-live:
			var e domain.Event
			if json.Unmarshal(data, &e) == nil {
				send(e)
			}
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n") // comentário SSE: mantém a conexão viva
			flusher.Flush()
		}
	}
}

func (a *API) audit(w http.ResponseWriter, r *http.Request) {
	entries, err := a.P.Store.Audit(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	broken := governance.Verify(entries)
	if entries == nil {
		entries = []domain.AuditEntry{}
	}
	writeJSON(w, 200, map[string]any{"entries": entries, "intact": broken == -1, "broken_at": broken})
}

func (a *API) decide(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
		Reviewer string `json:"reviewer"`
		Note     string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeErr(w, 400, "JSON inválido")
		return
	}
	in.Reviewer = strings.TrimSpace(in.Reviewer)
	if in.Reviewer == "" {
		writeErr(w, 422, "informe quem está decidindo (reviewer)")
		return
	}
	if in.Decision != "approve" && in.Decision != "reject" {
		writeErr(w, 422, `decision deve ser "approve" ou "reject"`)
		return
	}
	if in.Decision == "reject" && strings.TrimSpace(in.Note) == "" {
		writeErr(w, 422, "rejeição precisa de justificativa (note)")
		return
	}
	c, err := a.P.Decide(r.Context(), chi.URLParam(r, "id"), in.Decision == "approve", in.Reviewer, in.Note)
	var inv domain.ErrInvalidTransition
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, err.Error())
	case errors.Is(err, store.ErrStale), errors.As(err, &inv):
		writeErr(w, 409, "o contrato não está aguardando aprovação")
	case err != nil:
		writeErr(w, 500, err.Error())
	default:
		writeJSON(w, 200, c)
	}
}

// Metrics é o painel FinOps, calculado do que está gravado (vale com api e
// worker em processos diferentes).
type Metrics struct {
	Contracts        int            `json:"contracts"`
	ByStatus         map[string]int `json:"by_status"`
	Clauses          int            `json:"clauses"`
	ByRoute          map[string]int `json:"by_route"`
	ByRisk           map[string]int `json:"by_risk"`
	InputTokens      int            `json:"input_tokens"`
	OutputTokens     int            `json:"output_tokens"`
	CostUSD          float64        `json:"cost_usd"`
	BaselineUSD      float64        `json:"baseline_usd"`
	SavingsPct       float64        `json:"savings_pct"`
	AvgLatencyMs     map[string]int `json:"avg_latency_ms"`
	PendingApprovals int            `json:"pending_approvals"`
}

func (a *API) metrics(w http.ResponseWriter, r *http.Request) {
	cs, err := a.P.Store.ListContracts(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, Summarize(cs))
}

func Summarize(cs []domain.Contract) Metrics {
	m := Metrics{ByStatus: map[string]int{}, ByRoute: map[string]int{}, ByRisk: map[string]int{}, AvgLatencyMs: map[string]int{}}
	latency := map[string]int64{}
	for _, c := range cs {
		m.Contracts++
		m.ByStatus[string(c.Status)]++
		if c.Status == domain.StatusAwaitingApproval {
			m.PendingApprovals++
		}
		for _, cl := range c.Clauses {
			if cl.Routed == "" {
				continue // ainda não classificada
			}
			m.Clauses++
			m.ByRoute[cl.Routed]++
			m.ByRisk[string(cl.Risk)]++
			m.InputTokens += cl.InputTokens
			m.OutputTokens += cl.OutputTokens
			m.CostUSD += cl.CostUSD
			m.BaselineUSD += cl.BaselineUSD
			latency[cl.Routed] += cl.LatencyMs
		}
	}
	for route, total := range latency {
		m.AvgLatencyMs[route] = int(total / int64(m.ByRoute[route]))
	}
	if m.BaselineUSD > 0 {
		m.SavingsPct = 100 * (1 - m.CostUSD/m.BaselineUSD)
	}
	return m
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
