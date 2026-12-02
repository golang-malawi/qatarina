package v1

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// ProjectAccessLocal is where the access middleware stores the signed-in
// user's *services.ProjectAccess for the project a request acts on.
const ProjectAccessLocal = "projectAccess"

const apiAccess = "apiv1:access"

func projectAccessFrom(c *fiber.Ctx) (*services.ProjectAccess, bool) {
	access, ok := c.Locals(ProjectAccessLocal).(*services.ProjectAccess)
	return access, ok && access != nil
}

// visibleProjects returns the projects the signed-in user can see, for
// filtering lists that span projects.
func visibleProjects(c *fiber.Ctx, accessService services.AccessService) (services.ProjectFilter, error) {
	return accessService.VisibleProjects(c.Context(), authutil.GetAuthUserID(c))
}

// accessErrorResponse turns an access service error into a response.
func accessErrorResponse(c *fiber.Ctx, logger logging.Logger, err error, what string) error {
	var ruleErr *services.AccessRuleError
	switch {
	case errors.As(err, &ruleErr):
		return problemdetail.Conflict(c, ruleErr.Message)
	case errors.Is(err, services.ErrForbidden):
		return problemdetail.Forbidden(c, "you do not have permission to "+what)
	case errors.Is(err, services.ErrNotFound):
		return problemdetail.NotFound(c, "not found")
	}
	logger.Error(apiAccess, "failed to "+what, "error", err)
	return problemdetail.ServerErrorProblem(c, "failed to "+what)
}

// GetMyProjectAccess godoc
//
//	@ID				GetMyProjectAccess
//	@Summary		What the signed-in user may do on a project
//	@Description	Returns the signed-in user's role on the project and what it allows, so clients can show only the actions that will succeed
//	@Tags			project-access
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Success		200			{object}	schema.ProjectAccessResponse
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/access [get]
func GetMyProjectAccess() fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		return c.JSON(access.Response())
	}
}

// ListProjectMembers godoc
//
//	@ID				ListProjectMembers
//	@Summary		List a project's members
//	@Description	List the people with access to a project and their roles
//	@Tags			project-access
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Success		200			{object}	schema.ProjectMemberListResponse
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/members [get]
func ListProjectMembers(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		members, err := accessService.ListMembers(c.Context(), access.ProjectID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list project members")
		}
		return c.JSON(schema.ProjectMemberListResponse{Members: members})
	}
}

// AddProjectMember godoc
//
//	@ID				AddProjectMember
//	@Summary		Add a member to a project
//	@Description	Give a user access to a project with the admin, editor or viewer role. Admins only.
//	@Tags			project-access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int								true	"Project ID"
//	@Param			request		body		schema.AddProjectMemberRequest	true	"Member to add"
//	@Success		200			{object}	schema.ProjectMemberListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/members [post]
func AddProjectMember(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		var request schema.AddProjectMemberRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := accessService.AddMember(c.Context(), access, request.UserID, schema.ProjectRole(request.Role)); err != nil {
			return accessErrorResponse(c, logger, err, "add the project member")
		}
		return respondWithMembers(c, accessService, logger, access.ProjectID)
	}
}

// UpdateProjectMemberRole godoc
//
//	@ID				UpdateProjectMemberRole
//	@Summary		Change a member's role
//	@Description	Change a project member's role. Admins only. The owner is always an admin.
//	@Tags			project-access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int										true	"Project ID"
//	@Param			userID		path		int										true	"User ID of the member"
//	@Param			request		body		schema.UpdateProjectMemberRoleRequest	true	"New role"
//	@Success		200			{object}	schema.ProjectMemberListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/members/{userID} [put]
func UpdateProjectMemberRole(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid userID")
		}
		var request schema.UpdateProjectMemberRoleRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := accessService.ChangeMemberRole(c.Context(), access, userID, schema.ProjectRole(request.Role), request.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "change the member's role")
		}
		return respondWithMembers(c, accessService, logger, access.ProjectID)
	}
}

// RemoveProjectMember godoc
//
//	@ID				RemoveProjectMember
//	@Summary		Remove a member from a project
//	@Description	End a user's membership of a project. Admins can remove anyone but the owner; any member can remove themselves to leave.
//	@Tags			project-access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int									true	"Project ID"
//	@Param			userID		path		int									true	"User ID of the member"
//	@Param			request		body		schema.RemoveProjectMemberRequest	false	"Optional reason"
//	@Success		200			{object}	schema.ProjectMemberListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/members/{userID} [delete]
func RemoveProjectMember(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid userID")
		}
		var request schema.RemoveProjectMemberRequest
		if len(c.Body()) > 0 {
			if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
				return problemdetail.ValidationErrors(c, "invalid data in the request", err)
			}
		}
		if err := accessService.RemoveMember(c.Context(), access, userID, request.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "remove the project member")
		}
		return respondWithMembers(c, accessService, logger, access.ProjectID)
	}
}

// TransferProjectOwnership godoc
//
//	@ID				TransferProjectOwnership
//	@Summary		Transfer ownership of a project
//	@Description	Make another admin of the project its owner. Only the current owner or a super admin can do this; the previous owner stays an admin.
//	@Tags			project-access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int										true	"Project ID"
//	@Param			request		body		schema.TransferProjectOwnershipRequest	true	"New owner"
//	@Success		200			{object}	schema.ProjectAccessResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/transfer-ownership [post]
func TransferProjectOwnership(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		var request schema.TransferProjectOwnershipRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := accessService.TransferOwnership(c.Context(), access, request.NewOwnerID, request.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "transfer ownership")
		}
		return respondWithAccess(c, accessService, logger, access)
	}
}

// UpdateProjectVisibility godoc
//
//	@ID				UpdateProjectVisibility
//	@Summary		Make a project public or private
//	@Description	Anyone signed in can view a public project; a private one is only visible to its members. Admins only.
//	@Tags			project-access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int										true	"Project ID"
//	@Param			request		body		schema.UpdateProjectVisibilityRequest	true	"Visibility"
//	@Success		200			{object}	schema.ProjectAccessResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/visibility [post]
func UpdateProjectVisibility(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		var request schema.UpdateProjectVisibilityRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := accessService.SetVisibility(c.Context(), access, *request.IsPublic, request.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "change the project's visibility")
		}
		return respondWithAccess(c, accessService, logger, access)
	}
}

// ListProjectAccessAudit godoc
//
//	@ID				ListProjectAccessAudit
//	@Summary		List a project's access audit log
//	@Description	Every change to who has access to the project and with what role, newest first. Admins only.
//	@Tags			project-access
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Param			page		query		int	false	"Page number, from 1"
//	@Param			pageSize	query		int	false	"Entries per page, at most 100"
//	@Success		200			{object}	schema.ProjectAccessAuditListResponse
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/access-audit [get]
func ListProjectAccessAudit(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		page := max(c.QueryInt("page", 1), 1)
		pageSize := min(max(c.QueryInt("pageSize", 20), 1), 100)
		entries, total, err := accessService.ListAudit(c.Context(), access.ProjectID, page, pageSize)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list the access audit log")
		}
		return c.JSON(schema.ProjectAccessAuditListResponse{
			Entries:    entries,
			Pagination: schema.Pagination{Total: total, Page: page, PageSize: pageSize},
		})
	}
}

// ListUserOwnedProjects godoc
//
//	@ID				ListUserOwnedProjects
//	@Summary		List the projects a user owns
//	@Description	Projects that must be handed over or settled before the user's account can be deleted, with the admins who could take each over. The user themself or a super admin only.
//	@Tags			users
//	@Produce		json
//	@Param			userID	path		int	true	"User ID"
//	@Success		200		{object}	schema.OwnedProjectListResponse
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/users/{userID}/owned-projects [get]
func ListUserOwnedProjects(accessService services.AccessService, userService services.UserService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid userID")
		}
		if ok, err := isSelfOrSuperAdmin(c, userService, userID); err != nil {
			logger.Error(apiAccess, "failed to load calling user", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to verify permissions")
		} else if !ok {
			return problemdetail.Forbidden(c, "only the account owner or a super admin can see this")
		}
		projects, err := accessService.OwnedProjects(c.Context(), userID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list owned projects")
		}
		return c.JSON(schema.OwnedProjectListResponse{Projects: projects})
	}
}

func isSelfOrSuperAdmin(c *fiber.Ctx, userService services.UserService, userID int64) (bool, error) {
	callerID := authutil.GetAuthUserID(c)
	if callerID == userID {
		return true, nil
	}
	caller, err := userService.GetOne(c.Context(), int32(callerID))
	if err != nil {
		return false, err
	}
	return caller.IsSuperAdmin, nil
}

func respondWithMembers(c *fiber.Ctx, accessService services.AccessService, logger logging.Logger, projectID int64) error {
	members, err := accessService.ListMembers(c.Context(), projectID)
	if err != nil {
		return accessErrorResponse(c, logger, err, "list project members")
	}
	return c.JSON(schema.ProjectMemberListResponse{Members: members})
}

func respondWithAccess(c *fiber.Ctx, accessService services.AccessService, logger logging.Logger, previous *services.ProjectAccess) error {
	access, err := accessService.ProjectAccess(c.Context(), previous.UserID, previous.ProjectID)
	if err != nil {
		return accessErrorResponse(c, logger, err, "load project access")
	}
	return c.JSON(access.Response())
}

// onlyVisible keeps the items whose project the user can see.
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
