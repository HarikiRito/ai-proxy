package routing

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/providers"
)

// injectUsage reports whether this attempt asks the upstream for a final usage chunk the client did not request,
// so cache hits stay observable; the chunk is stripped again before the client sees it.
func (r *request) injectUsage(a attempt) bool {
	if !r.stream || r.pl.path != "/chat/completions" || a.t.provider.Kind != providers.KindOpenAICompatible {
		return false
	}
	var so struct {
		IncludeUsage bool `json:"include_usage"`
	}
	_ = json.Unmarshal(r.pl.body["stream_options"], &so)
	return !so.IncludeUsage
}

// withIncludeUsage sets include_usage on a stream_options value, keeping its other fields.
func withIncludeUsage(raw json.RawMessage) json.RawMessage {
	opts := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &opts)
	if opts == nil {
		opts = map[string]json.RawMessage{}
	}
	opts["include_usage"] = json.RawMessage("true")
	out, _ := json.Marshal(opts)
	return out
}

// dropUsageChunk removes the usage-only chunk (no choices) from a chat stream; every other event passes byte for byte.
func dropUsageChunk(s io.ReadCloser) io.ReadCloser {
	return &usageDropper{ReadCloser: s, br: bufio.NewReader(s)}
}

type usageDropper struct {
	io.ReadCloser
	br      *bufio.Reader
	pending []byte
	err     error
}

func (d *usageDropper) Read(p []byte) (int, error) {
	for len(d.pending) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		d.fill()
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}

// fill reads one SSE event (up to its blank line) and queues it unless it is the usage-only chunk.
func (d *usageDropper) fill() {
	var ev []byte
	for {
		line, err := d.br.ReadBytes('\n')
		ev = append(ev, line...)
		if err != nil {
			d.err = err
			break
		}
		if len(bytes.TrimRight(line, "\r\n")) == 0 {
			break
		}
	}
	if !usageOnly(ev) {
		d.pending = ev
	}
}

func usageOnly(ev []byte) bool {
	data, ok := bytes.CutPrefix(bytes.TrimSpace(ev), []byte("data:"))
	if !ok || !bytes.Contains(data, usageMarker) {
		return false
	}
	var in struct {
		Choices *[]json.RawMessage
		Usage   json.RawMessage
	}
	return json.Unmarshal(data, &in) == nil && in.Choices != nil && len(*in.Choices) == 0 && present(in.Usage)
}
