package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/app"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/config"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

const sample = `CLÁUSULA 1 - O pagamento será feito em 30 dias após a emissão da nota fiscal.

CLÁUSULA 2 - A CONTRATADA responde de forma ilimitada por qualquer dano. Contato: CPF 529.982.247-25.`

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	p, cleanup, err := app.Build(ctx, config.Config{Router: config.Load().Router, CacheSim: 0.97})
	t.Cleanup(cleanup)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&API{P: p, CORSOrigin: "*"}).Routes())
	t.Cleanup(srv.Close)
	return srv
}

func post(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	res, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestFlowOverHTTPWithSSE(t *testing.T) {
	srv := newServer(t)
	res := post(t, srv.URL+"/api/contracts", map[string]string{"title": "Teste", "text": sample})
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("upload: %d", res.StatusCode)
	}
	var created struct{ ID string }
	_ = json.NewDecoder(res.Body).Decode(&created)

	// o SSE entrega a timeline até a etapa humana
	sse, err := http.Get(srv.URL + "/api/contracts/" + created.ID + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer sse.Body.Close()
	stages := map[string]bool{}
	sc := bufio.NewScanner(sse.Body)
	timeout := time.AfterFunc(3*time.Second, func() { sse.Body.Close() })
	defer timeout.Stop()
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var e domain.Event
		_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &e)
		stages[e.Stage] = true
		if e.Status == domain.StatusAwaitingApproval {
			break
		}
	}
	for _, s := range []string{"upload", "ingest", "rag", "router", "hitl"} {
		if !stages[s] {
			t.Fatalf("SSE não mandou a etapa %s: %v", s, stages)
		}
	}

	// rejeitar sem justificativa não passa
	if r := post(t, srv.URL+"/api/contracts/"+created.ID+"/decision", map[string]string{"decision": "reject", "reviewer": "ana"}); r.StatusCode != 422 {
		t.Fatalf("rejeição sem nota: esperava 422, veio %d", r.StatusCode)
	}
	if r := post(t, srv.URL+"/api/contracts/"+created.ID+"/decision", map[string]string{"decision": "approve", "reviewer": "ana"}); r.StatusCode != 200 {
		t.Fatalf("aprovação: %d", r.StatusCode)
	}
	if r := post(t, srv.URL+"/api/contracts/"+created.ID+"/decision", map[string]string{"decision": "approve", "reviewer": "ana"}); r.StatusCode != 409 {
		t.Fatalf("segunda aprovação: esperava 409, veio %d", r.StatusCode)
	}

	var audit struct {
		Intact  bool
		Entries []domain.AuditEntry
	}
	ar, _ := http.Get(srv.URL + "/api/contracts/" + created.ID + "/audit")
	_ = json.NewDecoder(ar.Body).Decode(&audit)
	if !audit.Intact || len(audit.Entries) != 6 {
		t.Fatalf("trilha: intact=%v, %d elos", audit.Intact, len(audit.Entries))
	}

	var m Metrics
	mr, _ := http.Get(srv.URL + "/api/metrics")
	_ = json.NewDecoder(mr.Body).Decode(&m)
	if m.Clauses != 2 || m.ByRoute["reasoning"] != 1 || m.SavingsPct <= 0 {
		t.Fatalf("métricas FinOps inesperadas: %+v", m)
	}

	cr, _ := http.Get(srv.URL + "/api/contracts/" + created.ID)
	var body bytes.Buffer
	_, _ = body.ReadFrom(cr.Body)
	if strings.Contains(body.String(), "529.982.247-25") {
		t.Fatal("CPF voltou pela API")
	}
}

func TestUploadValidation(t *testing.T) {
	srv := newServer(t)
	if r := post(t, srv.URL+"/api/contracts", map[string]string{"text": "curto"}); r.StatusCode != 422 {
		t.Fatalf("texto curto: esperava 422, veio %d", r.StatusCode)
	}
	big := strings.Repeat("a", MaxUpload+1)
	if r := post(t, srv.URL+"/api/contracts", map[string]string{"text": big}); r.StatusCode != 400 {
		t.Fatalf("acima do limite: esperava 400, veio %d", r.StatusCode)
	}
	if r, _ := http.Get(srv.URL + "/api/contracts/nao-existe/events"); r.StatusCode != 404 {
		t.Fatalf("SSE de contrato inexistente: esperava 404, veio %d", r.StatusCode)
	}
}
