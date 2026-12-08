// Handlers for Testers endpoints
package v1

import (
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// ListTesters godoc
//
//	@ID				ListTesters
//	@Summary		List all Testers
//	@Description	List all Testers
//	@Tags			testers
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	schema.TesterListResponse
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/testers [get]
func ListTesters(testerService services.TesterService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		filter, err := visibleProjects(c, accessService)
		if err != nil {
			logger.Error(loggedmodule.ApiTesters, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch testers")
		}
		testers, err := testerService.FindAll(c.Context(), filter)
		if err != nil {
			logger.Error(loggedmodule.ApiTesters, "failed to fetch testers", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch testers")
		}
		return c.JSON(fiber.Map{
			"testers": testers,
		})
	}
}

// SearchTesters godoc
//
//	@ID				SearchTesters
//	@Summary		Search all Testers
//	@Description	Search all Testers
//	@Tags			testers
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	interface{}
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/testers.query [get]
func SearchTesters(testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectIDParam := c.Query("q", "")
		projectID, err := strconv.Atoi(projectIDParam)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to process request project id")
		}
		testers, err := testerService.FindByProjectID(c.Context(), int64(projectID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Info(loggedmodule.ApiTesters, "no testers found", "error", err)
				return c.JSON([]schema.Tester{})
			}
			logger.Error(loggedmodule.ApiTesters, "failed to find testers", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to find testers")
		}
		return c.JSON(testers)
	}
}

// GetOneTester godoc
//
//	@ID				GetOneTester
//	@Summary		Get a Tester by ID
//	@Description	Get a Tester by ID
//	@Tags			testers
//	@Accept			json
//	@Produce		json
//	@Param			testerID	path		string	true	"Tester ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/testers/{testerID} [get]
func GetOneTester(testerService services.TesterService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testerID, err := c.ParamsInt("testerID", 0)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to parse tester id data in request")
		}

		tester, err := testerService.FindByID(c.Context(), int32(testerID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Info(loggedmodule.ApiTesters, "no project tester found", "error", err)
				return problemdetail.NotFound(c, "no project tester found")
			}
			logger.Error(loggedmodule.ApiTesters, "failed to retrieve project tester", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to retrieve project tester")
		}
		filter, err := visibleProjects(c, accessService)
		if err != nil {
			logger.Error(loggedmodule.ApiTesters, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to retrieve project tester")
		}
		if !filter.Allows(tester.ProjectID) {
			return problemdetail.NotFound(c, "no project tester found")
		}
		return c.JSON(tester)
	}
}

// UpdateProjectTesterRole godoc
//
//	@ID				UpdateProjectTesterRole
//	@Summary		Change a tester's role on a project
//	@Description	Change the job role (lead, engineer, client, ...) of a tester on one project. Editors and admins only.
//	@Tags			testers
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int							true	"Project ID"
//	@Param			userID		path		int							true	"User ID of the tester"
//	@Param			request		body		schema.UpdateTesterRoleRequest	true	"New role"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/testers/{userID}/role [post]
func UpdateProjectTesterRole(testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for userID")
		}
		var request schema.UpdateTesterRoleRequest
		if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}
		if err := testerService.UpdateRoleInProject(c.Context(), projectID, userID, request.Role); err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(c, "no tester found on this project")
			}
			logger.Error(loggedmodule.ApiTesters, "failed to update tester role", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to update tester role")
		}
		return c.JSON(fiber.Map{"message": "Tester role updated"})
	}
}

// RemoveProjectTester godoc
//
//	@ID				RemoveProjectTester
//	@Summary		Remove a tester from a project
//	@Description	Remove a tester from one project. They stay a project member. Admins only.
//	@Tags			testers
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Param			userID		path		int	true	"User ID of the tester"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/testers/{userID} [delete]
func RemoveProjectTester(testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		userID, err := common.ParseIDFromCtx(c, "userID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for userID")
		}
		if err := testerService.RemoveFromProject(c.Context(), projectID, userID); err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(c, "no tester found on this project")
			}
			logger.Error(loggedmodule.ApiTesters, "failed to remove tester", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to remove tester")
		}
		return c.JSON(fiber.Map{"message": "Tester removed from the project"})
	}
}

// InviteTester godoc
//
//	@ID				InviteTester
//	@Summary		Invite a tester by Email
//	@Description	Invite a tester by Email
//	@Tags			testers
//	@Accept			json
//	@Produce		json
//	@Param			email	path		string		true	"Email of tester"
//	@Param			request	body		interface{}	true	"Invite data"
//	@Success		200		{object}	interface{}
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/testers/invite/{email} [post]
func InviteTester(testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return problemdetail.NotImplemented(c, "failed to invite Tester")
	}
}

// DeleteTester godoc
//
//	@ID				DeleteTester
//	@Summary		Delete a Tester by ID
//	@Description	Delete a Tester by ID
//	@Tags			testers
//	@Accept			json
//	@Produce		json
//	@Param			testerID	path		string	true	"Tester ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/testers/{testerID} [delete]
func DeleteTester(testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testerID, err := c.ParamsInt("testerID", 0)
		if err != nil {
			return problemdetail.BadRequest(c, "invalid tester ID")
		}
		err = testerService.DeleteTester(c.Context(), int32(testerID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return problemdetail.NotFound(c, "tester not found")
			}
			logger.Error(loggedmodule.ApiTesters, "failed to delete tester", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to delete tester")
		}

		return c.JSON(fiber.Map{
			"message": "Tester deleted successfully",
		})
	}
}

// UpdateTesterRole godoc
//
//	@ID				UpdateTesterRole
//	@Summary		Updte a tester's role in a project
//	@Description	Updte a tester's role in a project
//	@Tags			testers
//	@Accept			json
//	@Produce		json
//	@Param			testerID	path		string	true	"Tester User ID"
//	@Param			request	body		schema.UpdateTesterRoleRequest	true	"New role"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/testers/{testerID}/update-role [post]
func UpdateTesterRole(testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testerID, err := c.ParamsInt("testerID", 0)
		if err != nil || testerID == 0 {
			return problemdetail.BadRequest(c, "invalid tester ID")
		}

		var request schema.UpdateTesterRoleRequest
		invalid, err := common.ParseBodyThenValidate(c, &request)
		if err != nil {
			return problemdetail.BadRequest(c, "invalid request body")
		}
		if invalid {
			return problemdetail.BadRequest(c, "validation failed")
		}

		err = testerService.UpdateRole(c.Context(), int32(testerID), request.Role)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return problemdetail.NotFound(c, "tester not found")
			}
			logger.Error(loggedmodule.ApiTesters, "failed to update tester role", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to update tester role")
		}

		return c.JSON(fiber.Map{
			"message": "Tester role updated",
		})

	}
}
