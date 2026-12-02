package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	apiv1 "github.com/golang-malawi/qatarina/internal/api/v1"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// resourceRef finds the things of one kind a request acts on. An empty result
// means the request doesn't name any, which only an optional reference allows.
type resourceRef struct {
	kind     services.ResourceKind
	optional bool
	lookup   func(c *fiber.Ctx) []string
}

// inPath refers to a path parameter, e.g. inPath(services.ResourceTestPlan, "testPlanID")
func inPath(kind services.ResourceKind, param string) resourceRef {
	return resourceRef{kind: kind, lookup: func(c *fiber.Ctx) []string {
		return nonEmpty(c.Params(param))
	}}
}

// inQuery refers to a query parameter
func inQuery(kind services.ResourceKind, param string) resourceRef {
	return resourceRef{kind: kind, lookup: func(c *fiber.Ctx) []string {
		return nonEmpty(c.Query(param))
	}}
}

// inBody refers to a field of a JSON or multipart body. A dotted field reads
// a nested JSON object, e.g. "selection.project_id".
func inBody(kind services.ResourceKind, field string) resourceRef {
	return resourceRef{kind: kind, lookup: func(c *fiber.Ctx) []string {
		if strings.HasPrefix(c.Get(fiber.HeaderContentType), fiber.MIMEMultipartForm) {
			return nonEmpty(c.FormValue(field))
		}
		return nonEmpty(scalar(jsonField(c, field)))
	}}
}

// inBodyArray refers to a field of every object in a JSON array, e.g.
// inBodyArray(kind, "test_results", "test_run_id").
func inBodyArray(kind services.ResourceKind, arrayField, field string) resourceRef {
	return resourceRef{kind: kind, lookup: func(c *fiber.Ctx) []string {
		items, _ := jsonField(c, arrayField).([]any)
		ids := make([]string, 0, len(items))
		for _, item := range items {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			ids = append(ids, nonEmpty(scalar(obj[field]))...)
		}
		return ids
	}}
}

// orSkip makes a reference optional: a request that doesn't name it passes.
func (r resourceRef) orSkip() resourceRef {
	r.optional = true
	return r
}

func jsonField(c *fiber.Ctx, field string) any {
	body := c.Body()
	if len(body) == 0 {
		return nil
	}
	var current any
	if err := json.Unmarshal(body, &current); err != nil {
		return nil
	}
	for _, key := range strings.Split(field, ".") {
		obj, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current = obj[key]
	}
	return current
}

func scalar(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%.0f", v)
	}
	return ""
}

// nonEmpty treats blank values and 0 (the zero value of an unset ID) as absent.
func nonEmpty(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" || v == "0" {
		return nil
	}
	return []string{v}
}

// requireProject lets a request through only when the signed-in user has perm
// on the project of every resource it names. A project the user can't see
// answers 404, so private projects aren't revealed; one they can see but may
// not change answers 403. The first project's access is stored for handlers.
func (api *API) requireProject(perm services.Permission, refs ...resourceRef) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userID := authutil.GetAuthUserID(c)
		checked := map[int64]bool{}
		for _, ref := range refs {
			ids := ref.lookup(c)
			if len(ids) == 0 {
				if ref.optional {
					continue
				}
				return problemdetail.BadRequest(c, fmt.Sprintf("the request must name a %s", ref.kind))
			}
			for _, id := range ids {
				projectID, err := api.AccessService.ResolveProjectID(c.Context(), ref.kind, id)
				if err != nil {
					if errors.Is(err, services.ErrNotFound) {
						return problemdetail.NotFound(c, fmt.Sprintf("%s not found", ref.kind))
					}
					api.logger.Error("access", "failed to resolve project", "kind", ref.kind, "id", id, "error", err)
					return problemdetail.ServerErrorProblem(c, "failed to check access")
				}
				if checked[projectID] {
					continue
				}
				access, err := api.AccessService.Authorize(c.Context(), userID, projectID, perm)
				if err != nil {
					switch {
					case errors.Is(err, services.ErrNotFound):
						return problemdetail.NotFound(c, fmt.Sprintf("%s not found", ref.kind))
					case errors.Is(err, services.ErrForbidden):
						return problemdetail.Forbidden(c, forbiddenMessage(perm))
					}
					api.logger.Error("access", "failed to check project access", "projectID", projectID, "error", err)
					return problemdetail.ServerErrorProblem(c, "failed to check access")
				}
				checked[projectID] = true
				if c.Locals(apiv1.ProjectAccessLocal) == nil {
					c.Locals(apiv1.ProjectAccessLocal, access)
				}
			}
		}
		return c.Next()
	}
}

// requireSuperAdmin lets only platform super admins through.
func (api *API) requireSuperAdmin() fiber.Handler {
	return func(c *fiber.Ctx) error {
		user, err := api.UserService.GetOne(c.Context(), int32(authutil.GetAuthUserID(c)))
		if err != nil {
			api.logger.Error("access", "failed to load user", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to check access")
		}
		if !user.IsSuperAdmin {
			return problemdetail.Forbidden(c, "only a super admin can do this")
		}
		return c.Next()
	}
}

func forbiddenMessage(perm services.Permission) string {
	switch perm {
	case services.PermissionEdit:
		return "you need the editor or admin role on this project to do this"
	case services.PermissionAdmin:
		return "you need the admin role on this project to do this"
	}
	return "you do not have access to this project"
}

// requireStoredFileAccess lets a request for an uploaded file through only
// when the signed-in user can view the project the file belongs to. Stored
// files are keyed by what owns them: documents/<projectID>/... for project
// documents and test-results/<resultID>/... for test result attachments.
// Anything else is not served.
func (api *API) requireStoredFileAccess() fiber.Handler {
	return func(c *fiber.Ctx) error {
		key, err := url.PathUnescape(c.Params("*"))
		if err != nil {
			return fiber.ErrNotFound
		}
		kind, id, ok := storedFileOwner(key)
		if !ok {
			return fiber.ErrNotFound
		}
		projectID, err := api.AccessService.ResolveProjectID(c.Context(), kind, id)
		if err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return fiber.ErrNotFound
			}
			api.logger.Error("access", "failed to resolve the project of a stored file", "key", key, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to check access")
		}
		if _, err := api.AccessService.Authorize(c.Context(), authutil.GetAuthUserID(c), projectID, services.PermissionView); err != nil {
			if errors.Is(err, services.ErrNotFound) || errors.Is(err, services.ErrForbidden) {
				return fiber.ErrNotFound
			}
			api.logger.Error("access", "failed to check access to a stored file", "key", key, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to check access")
		}
		return c.Next()
	}
}

// storedFileOwner finds what a storage key belongs to.
func storedFileOwner(key string) (services.ResourceKind, string, bool) {
	parts := strings.Split(strings.TrimPrefix(key, "/"), "/")
	if len(parts) < 3 || parts[1] == "" {
		return "", "", false
	}
	switch parts[0] {
	case "documents":
		return services.ResourceProject, parts[1], true
	case "test-results":
		return services.ResourceTestRunResult, parts[1], true
	}
	return "", "", false
}
