package gateway

import (
	"io"
	"net/http"
	"testing"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

func (e *env) decide(t *testing.T, body string) (reply, string) {
	t.Helper()
	return e.do(t, http.MethodPost, "/v1/decisions", body, map[string]string{"Authorization": "Bearer " + e.token, "Content-Type": "application/json"})
}

func TestDecisionPassThroughRewritesModelOnly(t *testing.T) {
	const client = `{"state":{"x": 1,  "y":[1, 2]},"model":"m","questions":["a <b>"]}`
	e := newEnv(t)
	var gotBody []byte
	var gotAuth, gotPath string
	e.upstream(t, "a", 1, func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		ok(`{"answers":[1]}`)(w, r)
	})
	e.routeKind(virtualmodels.KindDecision, []string{"a"})
	_, out := e.decide(t, client)
	want := `{"model":"real-a","questions":["a <b>"],"state":{"x": 1,  "y":[1, 2]}}`
	if string(gotBody) != want || out != `{"answers":[1]}` || gotAuth != "Bearer real-k-a" || gotPath != "/v1/decisions" {
		t.Fatalf("body %s auth %q path %q reply %s", gotBody, gotAuth, gotPath, out)
	}
}

func TestDecisionFailoverReplaysBody(t *testing.T) {
	e := newEnv(t)
	e.upstream(t, "a", 1, status(http.StatusBadGateway))
	var got []byte
	e.upstream(t, "b", 1, func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		ok(`{"from":"b"}`)(w, r)
	})
	e.routeKind(virtualmodels.KindDecision, []string{"a", "b"})
	if _, out := e.decide(t, `{"model":"m","state":1}`); out != `{"from":"b"}` || string(got) != `{"model":"real-b","state":1}` {
		t.Fatalf("reply %s body %s", out, got)
	}
}

func TestDecisionOnlyHitsOpenAICompatibleTargets(t *testing.T) {
	e := newEnv(t)
	e.claude(t, "c", 1, ok(`{"from":"claude"}`))
	e.routeKind(virtualmodels.KindDecision, []string{"c"})
	resp, out := e.decide(t, `{"model":"m"}`)
	wantError(t, resp, out, http.StatusServiceUnavailable, "no_available_provider")
}

func TestDecisionValidationAndKindGate(t *testing.T) {
	e := newEnv(t)
	e.upstream(t, "a", 1, ok(`{}`))
	e.routeKind(virtualmodels.KindDecision, []string{"a"})
	e.models["chatty"] = virtualmodels.Model{Name: "chatty", Kind: virtualmodels.KindChat}

	for name, tc := range map[string]struct {
		body string
		code string
		want int
	}{
		"chat model":    {`{"model":"chatty"}`, "wrong_model_kind", 400},
		"stream":        {`{"model":"m","stream":true}`, "invalid_request", 400},
		"missing model": {`{"state":1}`, "invalid_request", 400},
		"not json":      {`nope`, "invalid_request", 400},
	} {
		t.Run(name, func(t *testing.T) {
			resp, out := e.decide(t, tc.body)
			wantError(t, resp, out, tc.want, tc.code)
		})
	}

	resp, out := e.chat(t, `{"model":"m"}`)
	wantError(t, resp, out, http.StatusBadRequest, "wrong_model_kind")
}
