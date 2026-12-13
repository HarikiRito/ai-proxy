package routing

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/HarikiRito/ai-proxy/backend/internal/modules/pins"
)

const (
	maxPins        = 50_000
	pinFlushEvery  = 2 * time.Second
	pinFlushTimout = 10 * time.Second
)

type pin struct {
	entryID  string
	keyID    string
	lastUsed time.Time
}

func (p pin) is(a attempt) bool { return p.entryID == a.t.entry.ID && p.keyID == a.key.ID }

// PinDB persists pins; the pins module implements it.
type PinDB interface {
	Load(ctx context.Context, limit int) ([]pins.Pin, error)
	Apply(ctx context.Context, upserts []pins.Pin, deletes []string) error
}

// pinStore maps a conversation key to its pinned target and mirrors changes to the db off the hot path.
// Its mutex is a leaf: never held while taking Engine.mu.
type pinStore struct {
	mu sync.Mutex
	m  map[string]pin

	db      PinDB // nil = memory only
	started bool  // the writer runs
	log     *slog.Logger
	pending map[string]*pin // unwritten changes by key; nil = delete. Guarded by mu.
	stop    chan struct{}
	done    chan struct{}
}

func newPinStore(db PinDB, log *slog.Logger) *pinStore {
	return &pinStore{m: map[string]pin{}, db: db, log: log, pending: map[string]*pin{}, stop: make(chan struct{}), done: make(chan struct{})}
}

func (s *pinStore) get(key string) (pin, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.m[key]
	return p, ok
}

func (s *pinStore) set(key string, p pin) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[key]; !ok && len(s.m) >= maxPins {
		s.evictOldest()
	}
	s.m[key] = p
	s.note(key, &p)
}

// drop removes the pin only while it still names the failed target.
func (s *pinStore) drop(key string, failed pin) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.m[key]; ok && p.entryID == failed.entryID && p.keyID == failed.keyID {
		delete(s.m, key)
		s.note(key, nil)
	}
}

// evictOldest frees the slot of the least recently used pin; the caller holds s.mu.
func (s *pinStore) evictOldest() {
	var oldest string
	var at time.Time
	for k, p := range s.m {
		if oldest == "" || p.lastUsed.Before(at) {
			oldest, at = k, p.lastUsed
		}
	}
	delete(s.m, oldest)
	s.note(oldest, nil)
}

// note queues a change for the writer; the caller holds s.mu. Later changes of a key replace earlier ones.
func (s *pinStore) note(key string, p *pin) {
	if s.db != nil && (len(s.pending) < 2*maxPins || p == nil) {
		s.pending[key] = p
	}
}

// start fills the store from the db (pins already set win) and starts the writer.
func (s *pinStore) start(ctx context.Context) error {
	if s.db == nil {
		return nil
	}
	rows, err := s.db.Load(ctx, maxPins)
	go s.run(context.WithoutCancel(ctx))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started = true
	for _, r := range rows {
		if _, ok := s.m[r.Key]; !ok {
			s.m[r.Key] = pin{entryID: r.EntryID, keyID: r.KeyID, lastUsed: r.LastUsed}
		}
	}
	return err
}

// run writes pending changes every pinFlushEvery until stop closes, then once more.
func (s *pinStore) run(ctx context.Context) {
	defer close(s.done)
	t := time.NewTicker(pinFlushEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			s.flush(ctx)
		case <-s.stop:
			s.flush(ctx)
			return
		}
	}
}

// flush writes the pending changes; a failed batch is logged and dropped.
func (s *pinStore) flush(ctx context.Context) {
	s.mu.Lock()
	batch := s.pending
	s.pending = map[string]*pin{}
	s.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	var ups []pins.Pin
	var dels []string
	for k, p := range batch {
		if p == nil {
			dels = append(dels, k)
		} else {
			ups = append(ups, pins.Pin{Key: k, EntryID: p.entryID, KeyID: p.keyID, LastUsed: p.lastUsed})
		}
	}
	ctx, cancel := context.WithTimeout(ctx, pinFlushTimout)
	defer cancel()
	if err := s.db.Apply(ctx, ups, dels); err != nil {
		s.log.Error("write pins", "pins", len(batch), "err", err)
	}
}
