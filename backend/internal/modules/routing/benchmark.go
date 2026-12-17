package routing

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

const (
	benchTimeout = 5 * time.Second // from request start, first token wait included
	benchSnippet = 200
	benchBody    = `{"model":"","messages":[{"role":"user","content":"Count upward from 1, writing every number as an English word, separated by commas. Never stop."}],"max_tokens":1024,"stream":true,"stream_options":{"include_usage":true}}`
)

// BenchmarkResult is a token speed measurement; Tokens is the upstream's count unless Approx, then streamed chunks.
type BenchmarkResult struct {
	OK           bool
	TTFTMs       int
	DurationMs   int // first to last token
	Tokens       int
	TokensPerSec float64
	Approx       bool
	URL          string
	Snippet      string // the start of the generated text, or the failure message
}

// benchRun is what a stream showed: when content arrived and what the upstream reported.
type benchRun struct {
	first, last time.Time
	chunks      int
	text        strings.Builder
	usage       Usage
}

// BenchmarkModel streams one long chat answer from a provider model for up to benchTimeout, outside routing.
// Upstream failures are reported in the result, not as errors; the metered request is never retried.
func (e *Engine) BenchmarkModel(ctx context.Context, providerID, model string, kind virtualmodels.Kind) (BenchmarkResult, error) {
	if kind != virtualmodels.KindChat {
		return BenchmarkResult{}, probeError("benchmark supports chat only")
	}
	var body map[string]json.RawMessage
	_ = json.Unmarshal([]byte(benchBody), &body)
	pl := chatPayload(body)
	p, secret, err := e.probeTarget(ctx, providerID, pl)
	if err != nil {
		return BenchmarkResult{}, err
	}
	timeout := e.benchTimeout
	if timeout == 0 {
		timeout = benchTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res := BenchmarkResult{URL: upstreamURL(p, pl)}
	fail := func(msg string) (BenchmarkResult, error) {
		res.Snippet = clip(scrub(msg, secret), benchSnippet)
		return res, nil
	}
	req, err := probeRequest(ctx, p, pl, model, secret)
	if err != nil {
		return fail(err.Error())
	}
	start := e.now()
	resp, err := e.client.Do(req)
	if err != nil {
		return fail(err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4*benchSnippet))
		return fail(string(data))
	}
	run, err := readBench(resp.Body, dialectFor(p), e.now)
	// the deadline ends a healthy run; any other read failure only matters when nothing was measured
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && run.chunks < 2 {
		return fail(err.Error())
	}
	if run.chunks == 0 {
		return fail("no content before the benchmark ended")
	}
	run.fill(&res, start)
	res.Snippet = clip(scrub(res.Snippet, secret), benchSnippet)
	return res, nil
}

// fill sets the measured fields of res; OK stays false when too little arrived to measure a rate.
func (run *benchRun) fill(res *BenchmarkResult, start time.Time) {
	res.TTFTMs = int(run.first.Sub(start).Milliseconds())
	res.DurationMs = int(run.last.Sub(run.first).Milliseconds())
	res.Snippet = run.text.String()
	if run.chunks < 2 || res.DurationMs <= 0 {
		res.Snippet = "too little output to measure"
		return
	}
	res.Tokens = run.chunks
	// a count below the chunks seen is a partial one (Anthropic reports 1 at message start)
	if run.usage.Out != nil && *run.usage.Out >= run.chunks {
		res.Tokens = *run.usage.Out
	} else {
		res.Approx = true
	}
	res.TokensPerSec = float64(res.Tokens) / run.last.Sub(run.first).Seconds()
	res.OK = true
}

// add folds one SSE data payload into the run.
func (run *benchRun) add(data []byte, d Dialect, now func() time.Time) {
	if u, ok := d.StreamUsage(data); ok {
		run.usage.merge(u)
	}
	text := contentDelta(data)
	if text == "" {
		return
	}
	t := now()
	if run.chunks == 0 {
		run.first = t
	}
	run.last = t
	run.chunks++
	run.text.WriteString(text)
}

// readBench consumes an SSE stream until its end, [DONE] or a read error, stamping every content delta.
func readBench(r io.Reader, d Dialect, now func() time.Time) (benchRun, error) {
	var run benchRun
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:"))
		if data = bytes.TrimSpace(data); ok && string(data) == "[DONE]" {
			return run, nil
		} else if ok {
			run.add(data, d, now)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return run, err
		}
	}
}

// contentDelta is the answer text of one chat completions or Anthropic messages stream event.
func contentDelta(data []byte) string {
	var ev struct {
		Type    string
		Delta   struct{ Text string }
		Choices []struct{ Delta struct{ Content string } }
	}
	if json.Unmarshal(data, &ev) != nil {
		return ""
	}
	if ev.Type == "content_block_delta" {
		return ev.Delta.Text
	}
	if len(ev.Choices) > 0 {
		return ev.Choices[0].Delta.Content
	}
	return ""
}
