package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/mark3labs/mcp-go/mcp"
)

// Tools follow the same project access control as the REST API (discussion
// #464): reading needs view, creating and changing needs edit. A project the
// caller can't see is reported exactly like one that doesn't exist, so private
// projects aren't revealed.

// authorizeProject checks the caller has perm on the project, returning a tool
// error otherwise. A missing project fails the check too, so it doubles as the
// existence check.
func (s *Server) authorizeProject(ctx context.Context, projectID int64, perm services.Permission) *mcp.CallToolResult {
	identity, ok := identityFrom(ctx)
	if !ok {
		return mcp.NewToolResultError("not authenticated")
	}
	_, err := s.accessService.Authorize(ctx, identity.UserID, projectID, perm)
	s.logAccessFailure(err)
	return accessError(services.ResourceProject, projectID, projectID, perm, err)
}

// authorizeResource checks the caller has perm on the project that something
// belongs to, returning a tool error otherwise.
func (s *Server) authorizeResource(ctx context.Context, kind services.ResourceKind, id string, perm services.Permission) *mcp.CallToolResult {
	identity, ok := identityFrom(ctx)
	if !ok {
		return mcp.NewToolResultError("not authenticated")
	}
	projectID, err := s.accessService.ResolveProjectID(ctx, kind, id)
	if err != nil {
		s.logAccessFailure(err)
		return accessError(kind, id, 0, perm, err)
	}
	_, err = s.accessService.Authorize(ctx, identity.UserID, projectID, perm)
	s.logAccessFailure(err)
	return accessError(kind, id, projectID, perm, err)
}

// visibleProjects returns the projects the caller can see, for tools that list
// or search across projects.
func (s *Server) visibleProjects(ctx context.Context) (services.ProjectFilter, *mcp.CallToolResult) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return services.ProjectFilter{}, mcp.NewToolResultError("not authenticated")
	}
	filter, err := s.accessService.VisibleProjects(ctx, identity.UserID)
	if err != nil {
		s.logger.Error("mcp", "failed to load visible projects", "userID", identity.UserID, "error", err)
		return services.ProjectFilter{}, mcp.NewToolResultError("failed to check project access")
	}
	return filter, nil
}

// accessError turns the result of an access check into a tool error, or nil
// when access is allowed.
func accessError(kind services.ResourceKind, id any, projectID int64, perm services.Permission, err error) *mcp.CallToolResult {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, services.ErrNotFound):
		return mcp.NewToolResultError(fmt.Sprintf("%s %v not found", kind, id))
	case errors.Is(err, services.ErrForbidden):
		return mcp.NewToolResultError(fmt.Sprintf("you need %s on project %d to do this", requiredRole(perm), projectID))
	}
	return mcp.NewToolResultError(fmt.Sprintf("failed to check access to %s %v", kind, id))
}

// requiredRole names the project roles that grant a permission.
func requiredRole(perm services.Permission) string {
	switch perm {
	case services.PermissionEdit:
		return "the editor or admin role"
	case services.PermissionAdmin:
		return "the admin role"
	}
	return "access"
}

// onlyVisible keeps the items whose project the caller can see.
func onlyVisible[T any](items []T, filter services.ProjectFilter, projectOf func(T) int64) []T {
	if filter.All {
		return items
	}
	visible := make([]T, 0, len(items))
	for _, item := range items {
		if filter.Allows(projectOf(item)) {
			visible = append(visible, item)
		}
	}
	return visible
}

// logAccessFailure logs an access check that failed for a reason other than
// the caller lacking access, since the tool error doesn't carry the details.
func (s *Server) logAccessFailure(err error) {
	if err == nil || errors.Is(err, services.ErrNotFound) || errors.Is(err, services.ErrForbidden) {
		return
	}
	s.logger.Error("mcp", "failed to check project access", "error", err)
}

// checkInProject checks that something the caller named belongs to the project
// the tool runs in, so a tool authorized on one project can't reach into
// another. An ID of 0 means none was given. The error doesn't say which
// project it is in, since the caller may not be able to see that one.
func (s *Server) checkInProject(ctx context.Context, kind services.ResourceKind, id, projectID int64) *mcp.CallToolResult {
	if id == 0 {
		return nil
	}
	resourceProjectID, err := s.accessService.ResolveProjectID(ctx, kind, strconv.FormatInt(id, 10))
	if err != nil {
		s.logAccessFailure(err)
		return accessError(kind, id, 0, services.PermissionView, err)
	}
	if resourceProjectID != projectID {
		return mcp.NewToolResultError(fmt.Sprintf("%s %d is not in project %d", kind, id, projectID))
	}
	return nil
}

// authorizeID is authorizeResource for things with numeric IDs, such as test plans.
func (s *Server) authorizeID(ctx context.Context, kind services.ResourceKind, id int64, perm services.Permission) *mcp.CallToolResult {
	return s.authorizeResource(ctx, kind, strconv.FormatInt(id, 10), perm)
}
