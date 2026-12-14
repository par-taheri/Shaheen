package shaheen

import (
	"context"
	"maps"
	"net/http"
	"slices"
)

// Actor identifies the authenticated user executing a request. Host applications
// extract it via middleware or an ActorExtractor callback for audit tracking and
// lifecycle hooks.
type Actor struct {
	ID          string
	Role        string
	Permissions []string
	Meta        map[string]string
}

type actorContextKey struct{}

// WithActor attaches a defensive copy of actor to ctx.
func WithActor(ctx context.Context, actor Actor) context.Context {
	cloned := Actor{
		ID:          actor.ID,
		Role:        actor.Role,
		Permissions: slices.Clone(actor.Permissions),
		Meta:        maps.Clone(actor.Meta),
	}
	return context.WithValue(ctx, actorContextKey{}, cloned)
}

// ActorFromContext retrieves a defensive copy of the Actor stored in ctx, if present.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	if ctx == nil {
		return Actor{}, false
	}
	actor, ok := ctx.Value(actorContextKey{}).(Actor)
	if !ok {
		return Actor{}, false
	}
	return Actor{
		ID:          actor.ID,
		Role:        actor.Role,
		Permissions: slices.Clone(actor.Permissions),
		Meta:        maps.Clone(actor.Meta),
	}, true
}

// ActorExtractor resolves the current Actor from an incoming HTTP request.
// Generated net/http handlers invoke this hook when provided, falling back to
// ActorFromContext(r.Context()).
type ActorExtractor func(r *http.Request) (Actor, error)
