package pins

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HarikiRito/ai-proxy/backend/internal/ent"
	"github.com/HarikiRito/ai-proxy/backend/internal/platform/db"
)

type fixture struct {
	svc      *Service
	client   *ent.Client
	entries  []uuid.UUID
	keys     []uuid.UUID
	provider *ent.Provider
}

// newFixture has n entries and n keys, each of its own.
func newFixture(t *testing.T, n int) *fixture {
	t.Helper()
	ctx := context.Background()
	client, _, err := db.Open(ctx, "file:"+filepath.Join(t.TempDir(), "app.db")+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Schema.Create(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	f := &fixture{client: client, svc: New(Deps{DB: client, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})}
	f.provider = client.Provider.Create().SetName("p").SetKind("openai_compatible").SetBaseURL("http://p.test").SaveX(ctx)
	vm := client.VirtualModel.Create().SetName("m").SetKind("chat").SetStrategy("round_robin").SaveX(ctx)
	tier := client.VirtualModelTier.Create().SetModelID(vm.ID).SetPriority(1).SaveX(ctx)
	for i := range n {
		f.entries = append(f.entries, client.VirtualModelEntry.Create().SetTierID(tier.ID).SetProviderID(f.provider.ID).SetModel(fmt.Sprint("m", i)).SaveX(ctx).ID)
		f.keys = append(f.keys, client.ProviderKey.Create().SetProviderID(f.provider.ID).SetName(fmt.Sprint("k", i)).SetCiphertext([]byte{1}).SetMaxInFlight(1).SaveX(ctx).ID)
	}
	return f
}

func (f *fixture) pin(key string, i int, at time.Time) Pin {
	return Pin{Key: key, EntryID: f.entries[i].String(), KeyID: f.keys[i].String(), LastUsed: at}
}

func TestApplyThenLoadRoundTripsAndUpdatesInPlace(t *testing.T) {
	f, ctx, now := newFixture(t, 2), context.Background(), time.Unix(1000, 0).UTC()
	if err := f.svc.Apply(ctx, []Pin{f.pin("c1", 0, now), f.pin("c2", 1, now)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Apply(ctx, []Pin{f.pin("c1", 1, now.Add(time.Minute))}, []string{"c2"}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Load(ctx, 10)
	want := f.pin("c1", 1, now.Add(time.Minute))
	if err != nil || len(got) != 1 || got[0].Key != want.Key || got[0].EntryID != want.EntryID || got[0].KeyID != want.KeyID || !got[0].LastUsed.Equal(want.LastUsed) {
		t.Fatalf("got %+v err %v, want %+v only", got, err, want)
	}
}

func TestLoadKeepsMostRecentlyUsedWithinLimit(t *testing.T) {
	f, ctx, now := newFixture(t, 1), context.Background(), time.Unix(1000, 0).UTC()
	var in []Pin
	for i := range 5 {
		in = append(in, f.pin(fmt.Sprint("c", i), 0, now.Add(time.Duration(i)*time.Second)))
	}
	if err := f.svc.Apply(ctx, in, nil); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Load(ctx, 2)
	if err != nil || len(got) != 2 || got[0].Key != "c4" || got[1].Key != "c3" {
		t.Fatalf("got %+v err %v", got, err)
	}
	if n := f.client.Pin.Query().CountX(ctx); n != 2 {
		t.Fatalf("%d rows kept, want 2", n)
	}
}

func TestDeletingEntryOrKeyDropsItsPins(t *testing.T) {
	f, ctx, now := newFixture(t, 2), context.Background(), time.Unix(1000, 0).UTC()
	if err := f.svc.Apply(ctx, []Pin{f.pin("c0", 0, now), f.pin("c1", 1, now)}, nil); err != nil {
		t.Fatal(err)
	}
	f.client.VirtualModelEntry.DeleteOneID(f.entries[0]).ExecX(ctx)
	f.client.ProviderKey.DeleteOneID(f.keys[1]).ExecX(ctx)
	if got, err := f.svc.Load(ctx, 10); err != nil || len(got) != 0 {
		t.Fatalf("got %+v err %v, want none", got, err)
	}
}

func TestApplySkipsPinOfMissingTargetWithoutFailingBatch(t *testing.T) {
	f, ctx, now := newFixture(t, 1), context.Background(), time.Unix(1000, 0).UTC()
	ghost := Pin{Key: "ghost", EntryID: uuid.NewString(), KeyID: f.keys[0].String(), LastUsed: now}
	junk := Pin{Key: "junk", EntryID: "e1", KeyID: "k1", LastUsed: now}
	if err := f.svc.Apply(ctx, []Pin{ghost, junk, f.pin("ok", 0, now)}, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.Load(ctx, 10); len(got) != 1 || got[0].Key != "ok" {
		t.Fatalf("got %+v", got)
	}
}
