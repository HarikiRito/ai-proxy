package backend_test

import (
	"bytes"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestGoModHasNoPostgresDeps(t *testing.T) {
	for _, file := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"pgx", "testcontainers", "jackc"} {
			if strings.Contains(string(data), banned) {
				t.Errorf("%s still mentions %s", file, banned)
			}
		}
	}
}

func migrate(t *testing.T, dbFile string) string {
	t.Helper()
	if _, err := exec.LookPath("atlas"); err != nil {
		t.Fatal("atlas CLI required on PATH (https://atlasgo.io)")
	}
	var out bytes.Buffer
	cmd := exec.Command("make", "--no-print-directory", "migrate", "DB_FILE="+dbFile)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("make migrate: %v\n%s", err, out.String())
	}
	return out.String()
}

func TestMakeMigrateCreatesMissingDatabaseAndIsIdempotent(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "nested", "app.db")

	migrate(t, dbFile)

	conn, err := sql.Open("sqlite", "file:"+dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	tableExists := func(name string) bool {
		var found string
		err := conn.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&found)
		return err == nil
	}
	for _, table := range []string{"providers_providers", "providers_keys", "proxykeys_keys", "virtualmodels_models", "virtualmodels_tiers", "virtualmodels_entries"} {
		if !tableExists(table) {
			t.Errorf("%s table missing after migrate", table)
		}
	}
	if tableExists("settings") {
		t.Error("placeholder settings table must be dropped")
	}

	if out := migrate(t, dbFile); !strings.Contains(out, "No migration files to execute") {
		t.Fatalf("second apply should be a no-op, got:\n%s", out)
	}
}

func atlasApply(t *testing.T, dbFile string, args ...string) {
	t.Helper()
	out, err := exec.Command("atlas", append([]string{"migrate", "apply", "--url", "sqlite://" + dbFile + "?_fk=1", "--dir", "file://migrations"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("atlas: %v\n%s", err, out)
	}
}

func TestRemoveClaudeSubscriptionMigrationDropsAccountsAndKeepsOthers(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "app.db")
	run := func(args ...string) { atlasApply(t, dbFile, args...) }
	run("--to-version", "20261112105933")
	conn, err := sql.Open("sqlite", "file:"+dbFile+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	for _, q := range []string{
		`INSERT INTO providers_providers (id, name, kind, base_url, enabled, cache_affinity_seconds, created_at, updated_at) VALUES ('p1', 'openai', 'openai_compatible', 'https://x.test', 1, 600, '2026-01-01', '2026-01-01'), ('p2', 'sub', 'claude_subscription', 'http://sidecar:3000', 1, 600, '2026-01-01', '2026-01-01')`,
		`INSERT INTO providers_keys (id, name, ciphertext, auth_mode, enabled, max_in_flight, weight, created_at, updated_at, provider_keys) VALUES ('k1', 'main', x'01', 'api_key', 1, 2, 1, '2026-01-01', '2026-01-01', 'p1'), ('k2', 'acct', x'02', 'login_dir', 1, 1, 1, '2026-01-01', '2026-01-01', 'p2')`,
		`INSERT INTO virtualmodels_models (id, name, kind, strategy, cache_affinity, created_at, updated_at) VALUES ('m1', 'm', 'chat', 'round_robin', 0, '2026-01-01', '2026-01-01')`,
		`INSERT INTO virtualmodels_tiers (id, priority, virtual_model_tiers) VALUES ('t1', 1, 'm1')`,
		`INSERT INTO virtualmodels_entries (id, provider_id, model, weight, virtual_model_tier_entries) VALUES ('e1', 'p1', 'a', 1, 't1'), ('e2', 'p2', 'b', 1, 't1')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	run()
	count := func(q string) (n int) {
		t.Helper()
		if err := conn.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM providers_providers WHERE kind = 'claude_subscription'`); n != 0 {
		t.Fatalf("%d subscription providers left", n)
	}
	if p, k, e := count(`SELECT count(*) FROM providers_providers`), count(`SELECT count(*) FROM providers_keys`), count(`SELECT count(*) FROM virtualmodels_entries`); p != 1 || k != 1 || e != 1 {
		t.Fatalf("providers %d keys %d entries %d, want 1 each", p, k, e)
	}
	if n := count(`SELECT count(*) FROM pragma_table_info('providers_keys') WHERE name IN ('auth_mode', 'token_created_at')`); n != 0 {
		t.Fatal("auth columns not dropped")
	}
}

func TestPinsMigrationCascadesOnEntryAndKeyDelete(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "app.db")
	atlasApply(t, dbFile, "--to-version", "20261212200926")
	conn, err := sql.Open("sqlite", "file:"+dbFile+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	run := func(q string) {
		t.Helper()
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	run(`INSERT INTO providers_providers (id, name, kind, base_url, enabled, cache_affinity_seconds, created_at, updated_at) VALUES ('p1', 'openai', 'openai_compatible', 'https://x.test', 1, 600, '2026-01-01', '2026-01-01')`)
	run(`INSERT INTO providers_keys (id, name, ciphertext, enabled, max_in_flight, weight, created_at, updated_at, provider_keys) VALUES ('k1', 'a', x'01', 1, 2, 1, '2026-01-01', '2026-01-01', 'p1'), ('k2', 'b', x'02', 1, 2, 1, '2026-01-01', '2026-01-01', 'p1')`)
	run(`INSERT INTO virtualmodels_models (id, name, kind, strategy, cache_affinity, created_at, updated_at) VALUES ('m1', 'm', 'chat', 'round_robin', 0, '2026-01-01', '2026-01-01')`)
	run(`INSERT INTO virtualmodels_tiers (id, priority, virtual_model_tiers) VALUES ('t1', 1, 'm1')`)
	run(`INSERT INTO virtualmodels_entries (id, provider_id, model, weight, virtual_model_tier_entries) VALUES ('e1', 'p1', 'a', 1, 't1'), ('e2', 'p1', 'b', 1, 't1')`)
	atlasApply(t, dbFile)
	run(`INSERT INTO pins_pins (id, key, last_used_at, entry_id, provider_key_id) VALUES ('1', 'c1', '2026-01-01', 'e1', 'k1'), ('2', 'c2', '2026-01-01', 'e2', 'k2')`)
	if _, err := conn.Exec(`INSERT INTO pins_pins (id, key, last_used_at, entry_id, provider_key_id) VALUES ('3', 'c3', '2026-01-01', 'nope', 'k1')`); err == nil {
		t.Fatal("pin of a missing entry accepted")
	}
	run(`DELETE FROM virtualmodels_entries WHERE id = 'e1'`)
	run(`DELETE FROM providers_keys WHERE id = 'k2'`)
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM pins_pins`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d pins left, err %v", n, err)
	}
}

func TestEntryDropParamsMigrationKeepsExistingRows(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "app.db")
	atlasApply(t, dbFile, "--to-version", "20261213154108")
	conn, err := sql.Open("sqlite", "file:"+dbFile+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	for _, q := range []string{
		`INSERT INTO providers_providers (id, name, kind, base_url, enabled, cache_affinity_seconds, created_at, updated_at) VALUES ('p1', 'openai', 'openai_compatible', 'https://x.test', 1, 600, '2026-01-01', '2026-01-01')`,
		`INSERT INTO virtualmodels_models (id, name, kind, strategy, cache_affinity, created_at, updated_at) VALUES ('m1', 'm', 'chat', 'round_robin', 0, '2026-01-01', '2026-01-01')`,
		`INSERT INTO virtualmodels_tiers (id, priority, virtual_model_tiers) VALUES ('t1', 1, 'm1')`,
		`INSERT INTO virtualmodels_entries (id, provider_id, model, weight, virtual_model_tier_entries) VALUES ('e1', 'p1', 'a', 1, 't1')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	atlasApply(t, dbFile)
	if _, err := conn.Exec(`UPDATE virtualmodels_entries SET drop_params = '["top_k"]' WHERE id = 'e1'`); err != nil {
		t.Fatalf("drop_params column missing: %v", err)
	}
	var model string
	if err := conn.QueryRow(`SELECT model FROM virtualmodels_entries WHERE id = 'e1'`).Scan(&model); err != nil || model != "a" {
		t.Fatalf("entry lost: %q %v", model, err)
	}
}

func TestTierEnabledMigrationDefaultsExistingTiersAndKeepsChildren(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "app.db")
	atlasApply(t, dbFile, "--to-version", "20261213160827")
	conn, err := sql.Open("sqlite", "file:"+dbFile+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	for _, q := range []string{
		`INSERT INTO providers_providers (id, name, kind, base_url, enabled, cache_affinity_seconds, created_at, updated_at) VALUES ('p1', 'openai', 'openai_compatible', 'https://x.test', 1, 600, '2026-01-01', '2026-01-01')`,
		`INSERT INTO providers_keys (id, name, ciphertext, enabled, max_in_flight, weight, created_at, updated_at, provider_keys) VALUES ('k1', 'a', x'01', 1, 2, 1, '2026-01-01', '2026-01-01', 'p1')`,
		`INSERT INTO virtualmodels_models (id, name, kind, strategy, cache_affinity, created_at, updated_at) VALUES ('m1', 'm', 'chat', 'round_robin', 0, '2026-01-01', '2026-01-01')`,
		`INSERT INTO virtualmodels_tiers (id, priority, virtual_model_tiers) VALUES ('t1', 1, 'm1')`,
		`INSERT INTO virtualmodels_entries (id, provider_id, model, weight, virtual_model_tier_entries) VALUES ('e1', 'p1', 'a', 1, 't1')`,
		`INSERT INTO pins_pins (id, key, last_used_at, entry_id, provider_key_id) VALUES ('1', 'c1', '2026-01-01', 'e1', 'k1')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	atlasApply(t, dbFile)
	var enabled bool
	if err := conn.QueryRow(`SELECT enabled FROM virtualmodels_tiers WHERE id = 't1'`).Scan(&enabled); err != nil || !enabled {
		t.Fatalf("existing tier should be enabled: %v %v", enabled, err)
	}
	for _, table := range []string{"virtualmodels_entries", "pins_pins"} {
		var n int
		if err := conn.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%s: %d rows, err %v", table, n, err)
		}
	}
}

func TestProviderModelKindsMigrationBackfillsChatKind(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "app.db")
	atlasApply(t, dbFile, "--to-version", "20261214085550")
	conn, err := sql.Open("sqlite", "file:"+dbFile+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Exec(`INSERT INTO providers_providers (id, name, kind, base_url, enabled, models, cache_affinity_seconds, created_at, updated_at) VALUES
		('p1', 'a', 'openai_compatible', 'https://x.test', 1, '["m1","m2"]', 600, '2026-01-01', '2026-01-01'),
		('p2', 'b', 'openai_compatible', 'https://y.test', 1, NULL, 600, '2026-01-01', '2026-01-01'),
		('p3', 'c', 'openai_compatible', 'https://z.test', 1, '[]', 600, '2026-01-01', '2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	atlasApply(t, dbFile)
	want := map[string]string{"p1": `[{"id":"m1","kind":"chat"},{"id":"m2","kind":"chat"}]`, "p2": "", "p3": "[]"}
	for id, models := range want {
		var got sql.NullString
		if err := conn.QueryRow(`SELECT models FROM providers_providers WHERE id = ?`, id).Scan(&got); err != nil || got.String != models {
			t.Fatalf("%s: models %q, want %q (%v)", id, got.String, models, err)
		}
	}
	if _, err := conn.Exec(`UPDATE providers_providers SET paths = '{"chat":"/x"}'`); err != nil {
		t.Fatalf("paths column missing: %v", err)
	}
}
