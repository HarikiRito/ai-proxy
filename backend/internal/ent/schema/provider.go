package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// ProviderModel is one model id a provider serves, tagged with the model kind it is used for.
type ProviderModel struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Thinking []ThinkingLevel `json:"thinking,omitempty"`
}

// ThinkingLevel is a canonical thinking level a model supports and the JSON object patch that selects it.
type ThinkingLevel struct {
	Level  string `json:"level"`
	Params string `json:"params"`
}

// Provider is an upstream AI provider; owned by the providers module.
type Provider struct {
	ent.Schema
}

func (Provider) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "providers_providers"}}
}

func (Provider) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New),
		field.String("name").NotEmpty().Unique(),
		field.Enum("kind").Values("openai_compatible", "anthropic"),
		field.String("base_url").NotEmpty(),
		field.Bool("enabled").Default(true),
		field.JSON("models", []ProviderModel{}).Optional(),
		field.JSON("paths", map[string]string{}).Optional(), // model kind -> upstream path replacing the default
		field.Int("cache_affinity_seconds").Default(600).NonNegative(),
		field.Int("max_in_flight").Optional().Nillable().Positive(), // provider-wide cap; nil = unlimited
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (Provider) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("keys", ProviderKey.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

// ProviderKey is an encrypted API key of a provider; ciphertext never leaves the providers module.
type ProviderKey struct {
	ent.Schema
}

func (ProviderKey) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "providers_keys"}}
}

func (ProviderKey) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New),
		field.String("name").NotEmpty(),
		field.Bytes("ciphertext").Sensitive(),
		field.Bool("enabled").Default(true),
		field.Int("max_in_flight").Positive(),
		field.Int("weight").Default(1).Positive(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (ProviderKey) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("provider", Provider.Type).Ref("keys").Unique().Required(),
	}
}

func (ProviderKey) Indexes() []ent.Index {
	return []ent.Index{index.Fields("name").Edges("provider").Unique()}
}
