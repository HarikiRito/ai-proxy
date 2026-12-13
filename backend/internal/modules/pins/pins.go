// Package pins owns the persisted conversation pins: which provider key last served a conversation.
package pins

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/HarikiRito/ai-proxy/backend/internal/ent"
	entpin "github.com/HarikiRito/ai-proxy/backend/internal/ent/pin"
)

type Deps struct {
	DB  *ent.Client
	Log *slog.Logger // optional
}

type Service struct {
	db  *ent.Client
	log *slog.Logger
}

func New(d Deps) *Service {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{db: d.DB, log: d.Log}
}

// Pin is one conversation key and its target; ids are uuid strings.
type Pin struct {
	Key, EntryID, KeyID string
	LastUsed            time.Time
}

// Load returns the limit most recently used pins and deletes the older rows.
func (s *Service) Load(ctx context.Context, limit int) ([]Pin, error) {
	rows, err := s.db.Pin.Query().Order(ent.Desc(entpin.FieldLastUsedAt)).Limit(limit).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Pin, len(rows))
	for i, r := range rows {
		out[i] = Pin{Key: r.Key, EntryID: r.EntryID.String(), KeyID: r.ProviderKeyID.String(), LastUsed: r.LastUsedAt}
	}
	if len(rows) == limit {
		_, err = s.db.Pin.Delete().Where(entpin.LastUsedAtLT(rows[limit-1].LastUsedAt)).Exec(ctx)
	}
	return out, err
}

// Apply writes the upserts and deletes in one transaction. A pin whose entry or key no longer exists is
// skipped, so one stale row never fails the batch.
func (s *Service) Apply(ctx context.Context, upserts []Pin, deletes []string) error {
	tx, err := s.db.Tx(ctx)
	if err != nil {
		return err
	}
	if len(deletes) > 0 {
		if _, err := tx.Pin.Delete().Where(entpin.KeyIn(deletes...)).Exec(ctx); err != nil {
			return rollback(tx, err)
		}
	}
	for _, p := range upserts {
		entry, e1 := uuid.Parse(p.EntryID)
		key, e2 := uuid.Parse(p.KeyID)
		if e1 != nil || e2 != nil {
			continue
		}
		err := tx.Pin.Create().SetKey(p.Key).SetEntryID(entry).SetProviderKeyID(key).SetLastUsedAt(p.LastUsed.UTC()).
			OnConflictColumns(entpin.FieldKey).UpdateNewValues().Exec(ctx)
		if err != nil {
			s.log.Debug("skip pin", "err", err)
		}
	}
	return tx.Commit()
}

func rollback(tx *ent.Tx, err error) error {
	_ = tx.Rollback()
	return err
}
