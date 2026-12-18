package providers

import (
	"context"

	"github.com/google/uuid"

	"github.com/HarikiRito/ai-proxy/backend/internal/ent"
	entprovider "github.com/HarikiRito/ai-proxy/backend/internal/ent/provider"
	"github.com/HarikiRito/ai-proxy/backend/internal/ent/providerkey"
	"github.com/HarikiRito/ai-proxy/backend/internal/ent/schema"
	"github.com/HarikiRito/ai-proxy/backend/internal/modules/virtualmodels"
)

type store struct {
	db   *ent.Client
	mask func(ciphertext []byte) string
}

var errNotFound = userError("not found")

func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, errNotFound
	}
	return parsed, nil
}

// mapErr turns ent not-found and unique-constraint failures into user errors.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case ent.IsNotFound(err):
		return errNotFound
	case ent.IsConstraintError(err):
		return userError("name already exists")
	}
	return err
}

func (st *store) list(ctx context.Context) ([]Provider, error) {
	rows, err := st.db.Provider.Query().
		WithKeys(func(q *ent.ProviderKeyQuery) { q.Order(ent.Asc(providerkey.FieldCreatedAt)) }).
		Order(ent.Asc(entprovider.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Provider, len(rows))
	for i, row := range rows {
		out[i] = st.toProvider(row)
	}
	return out, nil
}

func (st *store) create(ctx context.Context, in ProviderInput) (Provider, error) {
	c := st.db.Provider.Create().
		SetName(*in.Name).
		SetKind(entprovider.Kind(*in.Kind)).
		SetBaseURL(*in.BaseURL)
	if in.Enabled != nil {
		c.SetEnabled(*in.Enabled)
	}
	if in.Models != nil {
		c.SetModels(toRowModels(in.Models))
	}
	if in.Paths != nil {
		c.SetPaths(toRowPaths(in.Paths))
	}
	if in.CacheAffinitySeconds != nil {
		c.SetCacheAffinitySeconds(*in.CacheAffinitySeconds)
	}
	if in.MaxInFlight != nil && *in.MaxInFlight > 0 {
		c.SetMaxInFlight(*in.MaxInFlight)
	}
	row, err := c.Save(ctx)
	if err != nil {
		return Provider{}, mapErr(err)
	}
	return st.toProvider(row), nil
}

func (st *store) update(ctx context.Context, id string, in ProviderInput) (Provider, error) {
	uid, err := parseID(id)
	if err != nil {
		return Provider{}, err
	}
	u := st.db.Provider.UpdateOneID(uid)
	if in.Name != nil {
		u.SetName(*in.Name)
	}
	if in.Kind != nil {
		u.SetKind(entprovider.Kind(*in.Kind))
	}
	if in.BaseURL != nil {
		u.SetBaseURL(*in.BaseURL)
	}
	if in.Enabled != nil {
		u.SetEnabled(*in.Enabled)
	}
	if in.Models != nil {
		u.SetModels(toRowModels(in.Models))
	}
	if in.Paths != nil {
		u.SetPaths(toRowPaths(in.Paths))
	}
	if in.CacheAffinitySeconds != nil {
		u.SetCacheAffinitySeconds(*in.CacheAffinitySeconds)
	}
	if in.MaxInFlight != nil {
		if *in.MaxInFlight > 0 {
			u.SetMaxInFlight(*in.MaxInFlight)
		} else {
			u.ClearMaxInFlight()
		}
	}
	if _, err := u.Save(ctx); err != nil {
		return Provider{}, mapErr(err)
	}
	row, err := st.db.Provider.Query().Where(entprovider.ID(uid)).WithKeys().Only(ctx)
	if err != nil {
		return Provider{}, mapErr(err)
	}
	return st.toProvider(row), nil
}

func (st *store) delete(ctx context.Context, id string) error {
	uid, err := parseID(id)
	if err != nil {
		return err
	}
	return mapErr(st.db.Provider.DeleteOneID(uid).Exec(ctx))
}

func (st *store) addKey(ctx context.Context, providerID string, in KeyInput, sealed []byte) (Key, error) {
	uid, err := parseID(providerID)
	if err != nil {
		return Key{}, err
	}
	if ok, err := st.db.Provider.Query().Where(entprovider.ID(uid)).Exist(ctx); err != nil || !ok {
		if err == nil {
			err = errNotFound
		}
		return Key{}, err
	}
	c := st.db.ProviderKey.Create().
		SetProviderID(uid).
		SetName(*in.Name).
		SetCiphertext(sealed).
		SetMaxInFlight(*in.MaxInFlight)
	if in.Enabled != nil {
		c.SetEnabled(*in.Enabled)
	}
	if in.Weight != nil {
		c.SetWeight(*in.Weight)
	}
	row, err := c.Save(ctx)
	if err != nil {
		return Key{}, mapErr(err)
	}
	return st.toKey(row), nil
}

func (st *store) updateKey(ctx context.Context, id string, in KeyInput, sealed []byte) (Key, error) {
	uid, err := parseID(id)
	if err != nil {
		return Key{}, err
	}
	u := st.db.ProviderKey.UpdateOneID(uid)
	if in.Name != nil {
		u.SetName(*in.Name)
	}
	if sealed != nil {
		u.SetCiphertext(sealed)
	}
	if in.Enabled != nil {
		u.SetEnabled(*in.Enabled)
	}
	if in.MaxInFlight != nil {
		u.SetMaxInFlight(*in.MaxInFlight)
	}
	if in.Weight != nil {
		u.SetWeight(*in.Weight)
	}
	row, err := u.Save(ctx)
	if err != nil {
		return Key{}, mapErr(err)
	}
	return st.toKey(row), nil
}

func (st *store) deleteKey(ctx context.Context, id string) error {
	uid, err := parseID(id)
	if err != nil {
		return err
	}
	return mapErr(st.db.ProviderKey.DeleteOneID(uid).Exec(ctx))
}

func (st *store) ciphertext(ctx context.Context, keyID string) ([]byte, error) {
	uid, err := parseID(keyID)
	if err != nil {
		return nil, err
	}
	row, err := st.db.ProviderKey.Get(ctx, uid)
	if err != nil {
		return nil, mapErr(err)
	}
	return row.Ciphertext, nil
}

func (st *store) toProvider(row *ent.Provider) Provider {
	p := Provider{
		ID:                   row.ID.String(),
		Name:                 row.Name,
		Kind:                 Kind(row.Kind),
		BaseURL:              row.BaseURL,
		Enabled:              row.Enabled,
		Models:               fromRowModels(row.Models),
		Paths:                fromRowPaths(row.Paths),
		CacheAffinitySeconds: row.CacheAffinitySeconds,
		Keys:                 make([]Key, len(row.Edges.Keys)),
	}
	for i, k := range row.Edges.Keys {
		p.Keys[i] = st.toKey(k)
		if k.Enabled {
			p.Capacity += k.MaxInFlight
		}
	}
	if row.MaxInFlight != nil {
		p.MaxInFlight = *row.MaxInFlight
		if p.Capacity > p.MaxInFlight {
			p.Capacity = p.MaxInFlight
		}
	}
	return p
}

func toRowModels(models []Model) []schema.ProviderModel {
	out := make([]schema.ProviderModel, len(models))
	for i, m := range models {
		out[i] = schema.ProviderModel{ID: m.ID, Kind: string(m.Kind)}
		for _, l := range m.Thinking {
			out[i].Thinking = append(out[i].Thinking, schema.ThinkingLevel(l))
		}
	}
	return out
}

func fromRowModels(rows []schema.ProviderModel) []Model {
	out := make([]Model, len(rows))
	for i, r := range rows {
		out[i] = Model{ID: r.ID, Kind: virtualmodels.Kind(r.Kind)}
		for _, l := range r.Thinking {
			out[i].Thinking = append(out[i].Thinking, ThinkingLevel(l))
		}
	}
	return out
}

func toRowPaths(paths []Path) map[string]string {
	out := make(map[string]string, len(paths))
	for _, o := range paths {
		out[string(o.Kind)] = o.Path
	}
	return out
}

// fromRowPaths lists overrides in model kind order, so the output is stable.
func fromRowPaths(row map[string]string) []Path {
	out := []Path{}
	for _, k := range modelKinds {
		if p := row[string(k)]; p != "" {
			out = append(out, Path{Kind: k, Path: p})
		}
	}
	return out
}

func (st *store) toKey(row *ent.ProviderKey) Key {
	return Key{
		ID:          row.ID.String(),
		Name:        row.Name,
		Enabled:     row.Enabled,
		MaxInFlight: row.MaxInFlight,
		Weight:      row.Weight,
		MaskedKey:   st.mask(row.Ciphertext),
	}
}

func (st *store) byIDs(ctx context.Context, ids []string) (map[string]Provider, error) {
	uids := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if uid, err := uuid.Parse(id); err == nil {
			uids = append(uids, uid)
		}
	}
	rows, err := st.db.Provider.Query().Where(entprovider.IDIn(uids...)).
		WithKeys(func(q *ent.ProviderKeyQuery) { q.Order(ent.Asc(providerkey.FieldCreatedAt)) }).
		All(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Provider, len(rows))
	for _, row := range rows {
		p := st.toProvider(row)
		out[p.ID] = p
	}
	return out, nil
}
