package graphqlapi

import (
	"context"
	"errors"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v4"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/services"
)

// viewer is the signed-in user a request runs as. The projects they can see
// are loaded once per request, the first time a resolver needs them.
type viewer struct {
	userID int64
	once   sync.Once
	filter services.ProjectFilter
	err    error
}

type viewerKey struct{}

// errNoViewer means the request reached a resolver without a signed-in user,
// which the authentication middleware should make impossible.
var errNoViewer = errors.New("no signed-in user")

func withViewer(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, viewerKey{}, &viewer{userID: userID})
}

// viewerFromFiber reads the user ID from the JWT the authentication
// middleware verified.
func viewerFromFiber(c *fiber.Ctx) (int64, bool) {
	token, ok := c.Locals("user").(*jwt.Token)
	if !ok {
		return 0, false
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return 0, false
	}
	userID, ok := claims["UserID"].(float64)
	return int64(userID), ok
}

// visible returns the projects the request's user can see. Every resolver
// that returns project data checks it, so private projects stay hidden.
func (r *Resolver) visible(ctx context.Context) (services.ProjectFilter, error) {
	v, ok := ctx.Value(viewerKey{}).(*viewer)
	if !ok {
		return services.ProjectFilter{}, errNoViewer
	}
	v.once.Do(func() {
		v.filter, v.err = r.svc.Access.VisibleProjects(ctx, v.userID)
	})
	return v.filter, v.err
}

// canSee reports whether the request's user can see a project.
func (r *Resolver) canSee(ctx context.Context, projectID int64) (bool, error) {
	filter, err := r.visible(ctx)
	if err != nil {
		return false, err
	}
	return filter.Allows(projectID), nil
}

// keepVisible keeps the items whose project the request's user can see.
func keepVisible[T any](r *Resolver, ctx context.Context, items []T, projectOf func(T) int64) ([]T, error) {
	filter, err := r.visible(ctx)
	if err != nil {
		return nil, err
	}
	if filter.All {
		return items, nil
	}
	out := make([]T, 0, len(items))
	for _, item := range items {
		if filter.Allows(projectOf(item)) {
			out = append(out, item)
		}
	}
	return out, nil
}

func projectIDOf(p dbsqlc.Project) int64 { return int64(p.ID) }
