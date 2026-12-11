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

// OrgAccessLocal is where the access middleware stores the signed-in user's
// *services.OrgAccess for the organization a request acts on.
const OrgAccessLocal = "orgAccess"

const apiAccess = "apiv1:access"

func projectAccessFrom(c *fiber.Ctx) (*services.ProjectAccess, bool) {
	access, ok := c.Locals(ProjectAccessLocal).(*services.ProjectAccess)
	return access, ok && access != nil
}

func orgAccessFrom(c *fiber.Ctx) (*services.OrgAccess, bool) {
	access, ok := c.Locals(OrgAccessLocal).(*services.OrgAccess)
	return access, ok && access != nil
}

// visibleProjects returns the projects the signed-in user can see, for
// filtering lists that span projects.
func visibleProjects(c *fiber.Ctx, accessService services.AccessService) (services.ProjectFilter, error) {
	return accessService.VisibleProjects(c.Context(), authutil.GetAuthUserID(c))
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

// accessErrorResponse turns an access or organization service error into a response.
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

func paging(c *fiber.Ctx) (int, int) {
	return max(c.QueryInt("page", 1), 1), min(max(c.QueryInt("pageSize", 20), 1), 100)
}

// ListPermissions godoc
//
//	@ID				ListPermissions
//	@Summary		List every permission a role can grant
//	@Tags			access
//	@Produce		json
//	@Success		200	{object}	schema.PermissionListResponse
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/permissions [get]
func ListPermissions(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		perms, err := accessService.ListPermissions(c.Context())
		if err != nil {
			return accessErrorResponse(c, logger, err, "list permissions")
		}
		return c.JSON(schema.PermissionListResponse{Permissions: perms})
	}
}

// GetMyProjectAccess godoc
//
//	@ID				GetMyProjectAccess
//	@Summary		What the signed-in user may do on a project
//	@Description	The signed-in user's roles on the project and the permissions they give, so clients only offer actions that will succeed
//	@Tags			access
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

// ListProjectCollaborators godoc
//
//	@ID				ListProjectCollaborators
//	@Summary		List a project's collaborators
//	@Description	People with access to this project only, with one of its organization's roles. Organization members have access through their organization role.
//	@Tags			access
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Success		200			{object}	schema.ProjectCollaboratorListResponse
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/collaborators [get]
func ListProjectCollaborators(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		return respondWithCollaborators(c, accessService, logger, access.ProjectID)
	}
}

// AddProjectCollaborator godoc
//
//	@ID				AddProjectCollaborator
//	@Summary		Add a collaborator to a project
//	@Description	Give a user access to this project only, with one of the organization's roles. Needs project.manage_access, and you can only give a role whose permissions you have.
//	@Tags			access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int						true	"Project ID"
//	@Param			request		body		schema.AddMemberRequest	true	"Collaborator and role"
//	@Success		200			{object}	schema.ProjectCollaboratorListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/collaborators [post]
func AddProjectCollaborator(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		var request schema.AddMemberRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := accessService.AddCollaborator(c.Context(), access, request.UserID, request.RoleID); err != nil {
			return accessErrorResponse(c, logger, err, "add the collaborator")
		}
		return respondWithCollaborators(c, accessService, logger, access.ProjectID)
	}
}

// UpdateProjectCollaboratorRole godoc
//
//	@ID				UpdateProjectCollaboratorRole
//	@Summary		Change a collaborator's role
//	@Tags			access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int							true	"Project ID"
//	@Param			userID		path		int							true	"User ID of the collaborator"
//	@Param			request		body		schema.ChangeRoleRequest	true	"New role"
//	@Success		200			{object}	schema.ProjectCollaboratorListResponse
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/collaborators/{userID} [put]
func UpdateProjectCollaboratorRole(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid userID")
		}
		var request schema.ChangeRoleRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := accessService.ChangeCollaboratorRole(c.Context(), access, userID, request.RoleID, request.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "change the collaborator's role")
		}
		return respondWithCollaborators(c, accessService, logger, access.ProjectID)
	}
}

// RemoveProjectCollaborator godoc
//
//	@ID				RemoveProjectCollaborator
//	@Summary		Remove a collaborator from a project
//	@Description	Needs project.manage_access, except to remove yourself, which any collaborator may do to leave.
//	@Tags			access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int							true	"Project ID"
//	@Param			userID		path		int							true	"User ID of the collaborator"
//	@Param			request		body		schema.RemoveMemberRequest	false	"Optional reason"
//	@Success		200			{object}	schema.ProjectCollaboratorListResponse
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/collaborators/{userID} [delete]
func RemoveProjectCollaborator(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid userID")
		}
		var request schema.RemoveMemberRequest
		if len(c.Body()) > 0 {
			if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
				return problemdetail.ValidationErrors(c, "invalid data in the request", err)
			}
		}
		if err := accessService.RemoveCollaborator(c.Context(), access, userID, request.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "remove the collaborator")
		}
		return respondWithCollaborators(c, accessService, logger, access.ProjectID)
	}
}

// UpdateProjectVisibility godoc
//
//	@ID				UpdateProjectVisibility
//	@Summary		Make a project public or private
//	@Description	Anyone signed in can view a public project; a private one is only visible to roles with project.view. Needs project.manage_access.
//	@Tags			access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int										true	"Project ID"
//	@Param			request		body		schema.UpdateProjectVisibilityRequest	true	"Visibility"
//	@Success		200			{object}	schema.ProjectAccessResponse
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

// TransferProject godoc
//
//	@ID				TransferProject
//	@Summary		Move a project to another organization
//	@Description	Needs project.transfer on the project and project.create in the new organization. Collaborators are removed, since roles belong to the organization.
//	@Tags			access
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int								true	"Project ID"
//	@Param			request		body		schema.TransferProjectRequest	true	"New organization"
//	@Success		200			{object}	schema.ProjectAccessResponse
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/transfer [post]
func TransferProject(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		var request schema.TransferProjectRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := accessService.TransferProject(c.Context(), access, request.OrgID, request.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "move the project")
		}
		return respondWithAccess(c, accessService, logger, access)
	}
}

// ListProjectAccessAudit godoc
//
//	@ID				ListProjectAccessAudit
//	@Summary		List a project's access history
//	@Description	Every change to who has access to the project, newest first. Needs project.manage_access.
//	@Tags			access
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Param			page		query		int	false	"Page number, from 1"
//	@Param			pageSize	query		int	false	"Entries per page, at most 100"
//	@Success		200			{object}	schema.AccessAuditListResponse
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/access-audit [get]
func ListProjectAccessAudit(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		page, pageSize := paging(c)
		entries, total, err := accessService.ListProjectAudit(c.Context(), access.ProjectID, page, pageSize)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list the access history")
		}
		return c.JSON(schema.AccessAuditListResponse{
			Entries:    entries,
			Pagination: schema.Pagination{Total: total, Page: page, PageSize: pageSize},
		})
	}
}

// GetAccountDeletionCheck godoc
//
//	@ID				GetAccountDeletionCheck
//	@Summary		What must be settled before a user's account is deleted
//	@Description	Projects in the user's personal organization, and team organizations where they are the only owner, with the members who could take over. The user themself or a super admin only.
//	@Tags			users
//	@Produce		json
//	@Param			userID	path		int	true	"User ID"
//	@Success		200		{object}	schema.AccountDeletionCheck
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Router			/v1/users/{userID}/deletion-check [get]
func GetAccountDeletionCheck(accessService services.AccessService, userService services.UserService, logger logging.Logger) fiber.Handler {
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
		check, err := accessService.AccountDeletionCheck(c.Context(), userID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "check the account")
		}
		return c.JSON(check)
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

func respondWithCollaborators(c *fiber.Ctx, accessService services.AccessService, logger logging.Logger, projectID int64) error {
	collaborators, err := accessService.ListCollaborators(c.Context(), projectID)
	if err != nil {
		return accessErrorResponse(c, logger, err, "list collaborators")
	}
	return c.JSON(schema.ProjectCollaboratorListResponse{Collaborators: collaborators})
}

func respondWithAccess(c *fiber.Ctx, accessService services.AccessService, logger logging.Logger, previous *services.ProjectAccess) error {
	access, err := accessService.ProjectAccess(c.Context(), previous.UserID, previous.ProjectID)
	if err != nil {
		return accessErrorResponse(c, logger, err, "load project access")
	}
	return c.JSON(access.Response())
}

// ListProjectRoles godoc
//
//	@ID				ListProjectRoles
//	@Summary		List the roles a project's collaborators can have
//	@Description	The roles of the project's organization, for choosing a collaborator's role without being a member of the organization.
//	@Tags			access
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Success		200			{object}	schema.OrgRoleListResponse
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/roles [get]
func ListProjectRoles(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := projectAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "project not found")
		}
		roles, err := orgService.ListRoles(c.Context(), access.OrgID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list roles")
		}
		return c.JSON(schema.OrgRoleListResponse{Roles: roles})
	}
}
