package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"github.com/google/uuid"
)

// Pin ties a conversation to the provider key that served it last; owned by the pins module.
// Deleting the entry or the key deletes the pin.
type Pin struct {
	ent.Schema
}

func (Pin) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "pins_pins"}}
}

func (Pin) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New),
		field.String("key").NotEmpty().Unique(),
		field.UUID("entry_id", uuid.UUID{}),
		field.UUID("provider_key_id", uuid.UUID{}),
		field.Time("last_used_at").Default(time.Now),
	}
}

func (Pin) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("entry", VirtualModelEntry.Type).Field("entry_id").Unique().Required().Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("provider_key", ProviderKey.Type).Field("provider_key_id").Unique().Required().Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}
