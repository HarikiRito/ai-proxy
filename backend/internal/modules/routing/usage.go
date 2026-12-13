package routing

import (
	"bytes"
	"io"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

var usageMarker = []byte("usage")

func (u claudeUsage) tokens() Usage {
	prompt := u.prompt()
	return Usage{In: &prompt, Out: &u.OutputTokens, CacheRead: &u.CacheReadInputTokens, CacheCreation: &u.CacheCreationInputTokens}
}

// merge sets the fields v knows.
func (u *Usage) merge(v Usage) {
	for _, f := range [][2]**int{{&u.In, &v.In}, {&u.Out, &v.Out}, {&u.CacheRead, &v.CacheRead}, {&u.CacheCreation, &v.CacheCreation}} {
		if *f[1] != nil {
			*f[0] = *f[1]
		}
	}
}

func (u Usage) cacheHit() bool { return u.CacheRead != nil && *u.CacheRead > 0 }

// meter reports a chat answer's token counts through res.Meta.Usage, before any translation, read by the target's dialect.
// Buffered answers fill it now; streams fill it as the usage events pass, bytes untouched.
// The first cache read also fires r.onCache.
func (r *request) meter(a attempt, res Result) Result {
	if r.pl.kind != virtualmodels.KindChat || res.Status/100 != 2 {
		return res
	}
	d := dialectFor(a.t.provider)
	u := &Usage{}
	res.Meta.Usage = u
	if res.Stream == nil {
		*u, _ = d.Usage(res.Body)
		return res
	}
	res.Stream = watchLines(res.Stream, func(data []byte) {
		if v, ok := d.StreamUsage(data); ok {
			u.merge(v)
			if r.onCache != nil && u.cacheHit() {
				r.onCache()
				r.onCache = nil
			}
		}
	})
	return res
}

const maxScanLine = 1 << 20

// watchLines hands every SSE data line of a passthrough stream to fn; the bytes are never altered.
func watchLines(s io.ReadCloser, fn func([]byte)) io.ReadCloser {
	return &lineTee{ReadCloser: s, fn: fn}
}

type lineTee struct {
	io.ReadCloser
	fn  func([]byte)
	buf []byte
}

func (t *lineTee) Read(p []byte) (int, error) {
	n, err := t.ReadCloser.Read(p)
	if n > 0 {
		t.scan(p[:n])
	}
	return n, err
}

func (t *lineTee) scan(b []byte) {
	t.buf = append(t.buf, b...)
	for {
		line, rest, found := bytes.Cut(t.buf, []byte("\n"))
		if !found {
			break
		}
		if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			t.fn(data)
		}
		t.buf = rest
	}
	if len(t.buf) > maxScanLine {
		t.buf = nil
	}
}
