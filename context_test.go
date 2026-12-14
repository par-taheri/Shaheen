package shaheen_test

import (
	"context"
	"testing"

	"github.com/par-taheri/shaheen"
)

func TestActorContextIsolation(t *testing.T) {
	t.Parallel()

	if _, ok := shaheen.ActorFromContext(nil); ok {
		t.Fatal("expected false for nil context")
	}
	if _, ok := shaheen.ActorFromContext(context.Background()); ok {
		t.Fatal("expected false when no actor attached")
	}

	perms := []string{"users:read"}
	meta := map[string]string{"tenant": "main"}
	ctx := shaheen.WithActor(context.Background(), shaheen.Actor{
		ID:          "42",
		Role:        "admin",
		Permissions: perms,
		Meta:        meta,
	})

	// Mutate caller slice/map after storing in context to verify defensive copy.
	perms[0] = "tampered"
	meta["tenant"] = "evil"

	got, ok := shaheen.ActorFromContext(ctx)
	if !ok {
		t.Fatal("expected actor in context")
	}
	if got.ID != "42" || got.Role != "admin" {
		t.Fatalf("actor = %+v, want ID=42 Role=admin", got)
	}
	if got.Permissions[0] != "users:read" {
		t.Fatalf("permissions mutated: %v", got.Permissions)
	}
	if got.Meta["tenant"] != "main" {
		t.Fatalf("meta mutated: %v", got.Meta)
	}

	// Mutate retrieved copy and ensure context still holds original values.
	got.Permissions[0] = "changed"
	got.Meta["tenant"] = "changed"

	got2, _ := shaheen.ActorFromContext(ctx)
	if got2.Permissions[0] != "users:read" || got2.Meta["tenant"] != "main" {
		t.Fatalf("context actor polluted by caller mutation: %+v", got2)
	}
}
