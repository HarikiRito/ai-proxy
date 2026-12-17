package routing

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

const (
	benchWindow       = 5 * time.Second  // measured from the first streamed delta
	benchFirstTimeout = 60 * time.Second // the longest wait for that first delta
	benchSnippet      = 200
	benchBody         = `{"model":"","messages":[{"role":"user","content":"Count upward from 1, writing every number as an English word, separated by commas. Never stop."}],"max_tokens":1024,"stream":true,"stream_options":{"include_usage":true}}`
)

// BenchmarkResult is a token speed measurement; Tokens is the upstream's count unless Approx, then streamed chunks.
type BenchmarkResult struct {
	OK           bool
	TTFTMs       int
	DurationMs   int // first to last delta
	Tokens       int
	TokensPerSec float64
	Approx       bool
	URL          string
	Snippet      string // the start of the generated text, or the failure message
}

// benchRun is what a stream showed: when deltas arrived and what the upstream reported.
type benchRun struct {
	first, last time.Time
	chunks      int
	text        strings.Builder // answer text
	thinking    strings.Builder // reasoning text, the snippet only when there is no answer text
	usage       Usage
	onFirst     func() // runs at the first delta
}

var errNoToken = errors.New("no token")

// benchTimers cancels the run when no delta came within firstWait, or window after the first one.
func benchTimers(cancel context.CancelCauseFunc, window, firstWait time.Duration) (onFirst, stop func()) {
	first := time.AfterFunc(firstWait, func() { cancel(errNoToken) })
	var win *time.Timer
	onFirst = func() {
		if first.Stop() {
			win = time.AfterFunc(window, func() { cancel(nil) })
		}
	}
	return onFirst, func() {
		first.Stop()
		if win != nil {
			win.Stop()
		}
	}
}

// BenchmarkModel streams one long chat answer from a provider model, outside routing: it waits up to
// benchFirstTimeout for the first delta (answer or reasoning), then measures for benchWindow.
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
	window, firstWait := cmp.Or(e.benchWindow, benchWindow), cmp.Or(e.benchFirstTimeout, benchFirstTimeout)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	onFirst, stop := benchTimers(cancel, window, firstWait)
	defer stop()
	res := BenchmarkResult{URL: upstreamURL(p, pl)}
	fail := func(msg string) (BenchmarkResult, error) {
		if errors.Is(context.Cause(ctx), errNoToken) {
			msg = fmt.Sprintf("no token within %ds", int(firstWait.Seconds()))
		}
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
	run, err := readBench(resp.Body, dialectFor(p), e.now, onFirst)
	// the window ends a healthy run; any other read failure only matters when nothing was measured
	if err != nil && !errors.Is(err, context.Canceled) && run.chunks < 2 {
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
	if res.Snippet == "" {
		res.Snippet = run.thinking.String()
	}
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
	text, thinking := deltas(data)
	if text == "" && thinking == "" {
		return
	}
	t := now()
	if run.chunks == 0 {
		run.first = t
		run.onFirst()
	}
	run.last = t
	run.chunks++
	run.text.WriteString(text)
	run.thinking.WriteString(thinking)
}

// readBench consumes an SSE stream until its end, [DONE] or a read error, stamping every delta;
// onFirst runs once, at the first one.
func readBench(r io.Reader, d Dialect, now func() time.Time, onFirst func()) (benchRun, error) {
	run := benchRun{onFirst: onFirst}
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

// deltas is the answer and reasoning text of one chat completions or Anthropic messages stream event.
func deltas(data []byte) (content, thinking string) {
	var ev struct {
		Type    string
		Delta   struct{ Text, Thinking string }
		Choices []struct {
			Delta struct {
				Content          string
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string
			}
		}
	}
	if json.Unmarshal(data, &ev) != nil {
		return "", ""
	}
	if ev.Type == "content_block_delta" {
		return ev.Delta.Text, ev.Delta.Thinking
	}
	if len(ev.Choices) > 0 {
		d := ev.Choices[0].Delta
		return d.Content, cmp.Or(d.ReasoningContent, d.Reasoning)
	}
	return "", ""
}
