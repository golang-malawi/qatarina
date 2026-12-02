package v1

import (
	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// CreateOrg godoc
//
//	@ID				CreateOrg
//	@Summary		Create a new organization
//	@Description	Any signed-in user can create an organization. It starts with the owner, admin, editor and viewer roles, and its creator becomes the owner.
//	@Tags			organizations
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.CreateOrgRequest	true	"Organization data"
//	@Success		200		{object}	schema.Org
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs [post]
func CreateOrg(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req schema.CreateOrgRequest
		if _, err := common.ParseBodyThenValidate(c, &req); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		org, err := orgService.Create(c.Context(), req, authutil.GetAuthUserID(c))
		if err != nil {
			return accessErrorResponse(c, logger, err, "create the organization")
		}
		return c.JSON(org)
	}
}

// ListOrgs godoc
//
//	@ID				ListOrgs
//	@Summary		List the signed-in user's organizations
//	@Description	The organizations the signed-in user belongs to, with their role, personal one first. Super admins get every organization.
//	@Tags			organizations
//	@Produce		json
//	@Success		200	{object}	schema.OrgListResponse
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs [get]
func ListOrgs(orgService services.OrgService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userID := authutil.GetAuthUserID(c)
		// Users created before personal organizations existed get theirs here
		if _, err := accessService.EnsurePersonalOrg(c.Context(), userID); err != nil {
			return accessErrorResponse(c, logger, err, "load your personal organization")
		}
		orgs, err := orgService.ListForUser(c.Context(), userID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list organizations")
		}
		return c.JSON(schema.OrgListResponse{Total: len(orgs), Orgs: orgs})
	}
}

// GetOrg godoc
//
//	@ID				GetOrg
//	@Summary		Get an organization
//	@Description	Members and super admins only; anyone else gets not found.
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID	path		int	true	"Organization ID"
//	@Success		200		{object}	schema.Org
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID} [get]
func GetOrg(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		org, err := orgService.GetOne(c.Context(), access.OrgID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "load the organization")
		}
		org.RoleName = access.Role
		return c.JSON(org)
	}
}

// GetMyOrgAccess godoc
//
//	@ID				GetMyOrgAccess
//	@Summary		What the signed-in user may do in an organization
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID	path		int	true	"Organization ID"
//	@Success		200		{object}	schema.OrgAccessResponse
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/access [get]
func GetMyOrgAccess() fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		return c.JSON(access.Response())
	}
}

// UpdateOrg godoc
//
//	@ID				UpdateOrg
//	@Summary		Update an organization
//	@Description	Needs org.update.
//	@Tags			organizations
//	@Accept			json
//	@Produce		json
//	@Param			orgID	path		int						true	"Organization ID"
//	@Param			request	body		schema.UpdateOrgRequest	true	"Organization data"
//	@Success		200		{object}	schema.Org
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID} [put]
func UpdateOrg(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		var req schema.UpdateOrgRequest
		if _, err := common.ParseBodyThenValidate(c, &req); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := orgService.Update(c.Context(), access, req); err != nil {
			return accessErrorResponse(c, logger, err, "update the organization")
		}
		org, err := orgService.GetOne(c.Context(), access.OrgID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "load the organization")
		}
		return c.JSON(org)
	}
}

// DeleteOrg godoc
//
//	@ID				DeleteOrg
//	@Summary		Delete an organization
//	@Description	Needs org.delete. The organization must have no projects, and personal organizations can't be deleted.
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID	path		int	true	"Organization ID"
//	@Success		200		{object}	interface{}
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID} [delete]
func DeleteOrg(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		if err := orgService.DeleteOrg(c.Context(), access); err != nil {
			return accessErrorResponse(c, logger, err, "delete the organization")
		}
		return c.JSON(fiber.Map{"message": "organization deleted"})
	}
}

// ListOrgProjects godoc
//
//	@ID				ListOrgProjects
//	@Summary		List an organization's projects
//	@Description	Only the projects the signed-in user can see.
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID	path		int	true	"Organization ID"
//	@Success		200		{object}	schema.ProjectListResponse
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/projects [get]
func ListOrgProjects(orgService services.OrgService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		projects, err := orgService.ListProjects(c.Context(), access.OrgID)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list projects")
		}
		filter, err := visibleProjects(c, accessService)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list projects")
		}
		visible := onlyVisible(projects, filter, func(p dbsqlc.Project) int64 { return int64(p.ID) })
		return c.JSON(schema.ProjectListResponse{Projects: schema.NewProjectResponseList(visible)})
	}
}

// ListOrgMembers godoc
//
//	@ID				ListOrgMembers
//	@Summary		List an organization's members
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID	path		int	true	"Organization ID"
//	@Success		200		{object}	schema.OrgMemberListResponse
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/members [get]
func ListOrgMembers(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		return respondWithOrgMembers(c, orgService, logger, access.OrgID)
	}
}

// AddOrgMember godoc
//
//	@ID				AddOrgMember
//	@Summary		Add a member to an organization
//	@Description	Needs org.manage_members. You can only give a role whose permissions you have, and only owners can make owners. Personal organizations have only their owner.
//	@Tags			organizations
//	@Accept			json
//	@Produce		json
//	@Param			orgID	path		int						true	"Organization ID"
//	@Param			request	body		schema.AddMemberRequest	true	"Member and role"
//	@Success		200		{object}	schema.OrgMemberListResponse
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/members [post]
func AddOrgMember(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		var req schema.AddMemberRequest
		if _, err := common.ParseBodyThenValidate(c, &req); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := orgService.AddMember(c.Context(), access, req.UserID, req.RoleID); err != nil {
			return accessErrorResponse(c, logger, err, "add the member")
		}
		return respondWithOrgMembers(c, orgService, logger, access.OrgID)
	}
}

// UpdateOrgMemberRole godoc
//
//	@ID				UpdateOrgMemberRole
//	@Summary		Change a member's role
//	@Description	Needs org.manage_members. Only owners can change an owner's role, and the last owner can't be demoted.
//	@Tags			organizations
//	@Accept			json
//	@Produce		json
//	@Param			orgID	path		int							true	"Organization ID"
//	@Param			userID	path		int							true	"User ID of the member"
//	@Param			request	body		schema.ChangeRoleRequest	true	"New role"
//	@Success		200		{object}	schema.OrgMemberListResponse
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/members/{userID} [put]
func UpdateOrgMemberRole(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid userID")
		}
		var req schema.ChangeRoleRequest
		if _, err := common.ParseBodyThenValidate(c, &req); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := orgService.ChangeMemberRole(c.Context(), access, userID, req.RoleID, req.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "change the member's role")
		}
		return respondWithOrgMembers(c, orgService, logger, access.OrgID)
	}
}

// RemoveOrgMember godoc
//
//	@ID				RemoveOrgMember
//	@Summary		Remove a member from an organization
//	@Description	Needs org.manage_members, except to remove yourself, which any member may do to leave. The last owner can't leave or be removed.
//	@Tags			organizations
//	@Accept			json
//	@Produce		json
//	@Param			orgID	path		int							true	"Organization ID"
//	@Param			userID	path		int							true	"User ID of the member"
//	@Param			request	body		schema.RemoveMemberRequest	false	"Optional reason"
//	@Success		200		{object}	schema.OrgMemberListResponse
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/members/{userID} [delete]
func RemoveOrgMember(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid userID")
		}
		var req schema.RemoveMemberRequest
		if len(c.Body()) > 0 {
			if _, err := common.ParseBodyThenValidate(c, &req); err != nil {
				return problemdetail.ValidationErrors(c, "invalid data in the request", err)
			}
		}
		if err := orgService.RemoveMember(c.Context(), access, userID, req.Reason); err != nil {
			return accessErrorResponse(c, logger, err, "remove the member")
		}
		return respondWithOrgMembers(c, orgService, logger, access.OrgID)
	}
}

// ListOrgRoles godoc
//
//	@ID				ListOrgRoles
//	@Summary		List an organization's roles and their permissions
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID	path		int	true	"Organization ID"
//	@Success		200		{object}	schema.OrgRoleListResponse
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/roles [get]
func ListOrgRoles(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		return respondWithOrgRoles(c, orgService, logger, access.OrgID)
	}
}

// CreateOrgRole godoc
//
//	@ID				CreateOrgRole
//	@Summary		Create a role
//	@Description	Needs org.manage_roles. You can only grant permissions you have.
//	@Tags			organizations
//	@Accept			json
//	@Produce		json
//	@Param			orgID	path		int							true	"Organization ID"
//	@Param			request	body		schema.SaveOrgRoleRequest	true	"Role"
//	@Success		200		{object}	schema.OrgRoleListResponse
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/roles [post]
func CreateOrgRole(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		var req schema.SaveOrgRoleRequest
		if _, err := common.ParseBodyThenValidate(c, &req); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if _, err := orgService.CreateRole(c.Context(), access, req); err != nil {
			return accessErrorResponse(c, logger, err, "create the role")
		}
		return respondWithOrgRoles(c, orgService, logger, access.OrgID)
	}
}

// UpdateOrgRole godoc
//
//	@ID				UpdateOrgRole
//	@Summary		Change a role's name and permissions
//	@Description	Needs org.manage_roles. The owner role can't be changed, and you can only grant permissions you have.
//	@Tags			organizations
//	@Accept			json
//	@Produce		json
//	@Param			orgID	path		int							true	"Organization ID"
//	@Param			roleID	path		int							true	"Role ID"
//	@Param			request	body		schema.SaveOrgRoleRequest	true	"Role"
//	@Success		200		{object}	schema.OrgRoleListResponse
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/roles/{roleID} [put]
func UpdateOrgRole(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		roleID, err := common.ParseIDFromCtx(c, "roleID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid roleID")
		}
		var req schema.SaveOrgRoleRequest
		if _, err := common.ParseBodyThenValidate(c, &req); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := orgService.UpdateRole(c.Context(), access, roleID, req); err != nil {
			return accessErrorResponse(c, logger, err, "update the role")
		}
		return respondWithOrgRoles(c, orgService, logger, access.OrgID)
	}
}

// DeleteOrgRole godoc
//
//	@ID				DeleteOrgRole
//	@Summary		Delete a role
//	@Description	Needs org.manage_roles. Predefined roles and roles still given to someone can't be deleted.
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID	path		int	true	"Organization ID"
//	@Param			roleID	path		int	true	"Role ID"
//	@Success		200		{object}	schema.OrgRoleListResponse
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/roles/{roleID} [delete]
func DeleteOrgRole(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		roleID, err := common.ParseIDFromCtx(c, "roleID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid roleID")
		}
		if err := orgService.DeleteRole(c.Context(), access, roleID); err != nil {
			return accessErrorResponse(c, logger, err, "delete the role")
		}
		return respondWithOrgRoles(c, orgService, logger, access.OrgID)
	}
}

// ListOrgAccessAudit godoc
//
//	@ID				ListOrgAccessAudit
//	@Summary		List an organization's access history
//	@Description	Changes to members and roles, newest first. Needs org.manage_members.
//	@Tags			organizations
//	@Produce		json
//	@Param			orgID		path		int	true	"Organization ID"
//	@Param			page		query		int	false	"Page number, from 1"
//	@Param			pageSize	query		int	false	"Entries per page, at most 100"
//	@Success		200			{object}	schema.AccessAuditListResponse
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Router			/v1/orgs/{orgID}/access-audit [get]
func ListOrgAccessAudit(orgService services.OrgService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		access, ok := orgAccessFrom(c)
		if !ok {
			return problemdetail.NotFound(c, "organization not found")
		}
		page, pageSize := paging(c)
		entries, total, err := orgService.ListAudit(c.Context(), access.OrgID, page, pageSize)
		if err != nil {
			return accessErrorResponse(c, logger, err, "list the access history")
		}
		return c.JSON(schema.AccessAuditListResponse{
			Entries:    entries,
			Pagination: schema.Pagination{Total: total, Page: page, PageSize: pageSize},
		})
	}
}

func respondWithOrgMembers(c *fiber.Ctx, orgService services.OrgService, logger logging.Logger, orgID int64) error {
	members, err := orgService.ListMembers(c.Context(), orgID)
	if err != nil {
		return accessErrorResponse(c, logger, err, "list members")
	}
	return c.JSON(schema.OrgMemberListResponse{Members: members})
}

func respondWithOrgRoles(c *fiber.Ctx, orgService services.OrgService, logger logging.Logger, orgID int64) error {
	roles, err := orgService.ListRoles(c.Context(), orgID)
	if err != nil {
		return accessErrorResponse(c, logger, err, "list roles")
	}
	return c.JSON(schema.OrgRoleListResponse{Roles: roles})
}
