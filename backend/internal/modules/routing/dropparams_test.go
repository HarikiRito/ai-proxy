package routing

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

const dropBody = `{"model":"m","messages":[{"role":"user","content":"hi"}],"chat_template_kwargs":{"a":1},"tools":[{"x": 1}]}`

func dropRequest(t *testing.T, entries ...virtualmodels.Entry) *request {
	t.Helper()
	_, r, _ := setup(t, model(virtualmodels.StrategyRoundRobin, entries), prov("pa", key("ka", 1, 1)), prov("pb", key("kb", 1, 1)))
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(dropBody), &body); err != nil {
		t.Fatal(err)
	}
	r.pl = chatPayload(body)
	return r
}

func sentBody(r *request, entryID string) string {
	for _, tg := range r.chain[0].targets {
		if tg.entry.ID == entryID {
			out, _ := r.body(attempt{t: tg})
			return string(out)
		}
	}
	return ""
}

func TestDropParamsRemovesOnlyListedFieldsOnThatEntry(t *testing.T) {
	a, b := ent("a", "pa", 1), ent("b", "pb", 1)
	a.DropParams = []string{"chat_template_kwargs", "absent"}
	r := dropRequest(t, a, b)
	want := `{"messages":[{"role":"user","content":"hi"}],"model":"a","tools":[{"x": 1}]}`
	if got := sentBody(r, "a"); got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	if got := sentBody(r, "b"); !strings.Contains(got, `"chat_template_kwargs":{"a":1}`) {
		t.Fatalf("other target lost the field: %s", got)
	}
}

func TestEmptyDropParamsIsByteIdentical(t *testing.T) {
	for _, drop := range [][]string{nil, {}} {
		e := ent("a", "pa", 1)
		e.DropParams = drop
		r := dropRequest(t, e)
		if got, want := sentBody(r, "a"), string(withModel(r.pl.body, "a")); got != want {
			t.Fatalf("got %s\nwant %s", got, want)
		}
	}
}
