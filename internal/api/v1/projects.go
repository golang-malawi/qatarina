// Handlers for Projects endpoints
package v1

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/config"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// ListProject godoc
//
//	@ID				ListProject
//	@Summary		List Projects available on the platform
//	@Description	List Projects available on the platform
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	schema.ProjectListResponse
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects [get]
func ListProjects(projectService services.ProjectService, accessService services.AccessService) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		projects, err := projectService.FindAll(context.Background())
		if err != nil {
			return problemdetail.ServerErrorProblem(ctx, "failed to process request")
		}
		filter, err := visibleProjects(ctx, accessService)
		if err != nil {
			return problemdetail.ServerErrorProblem(ctx, "failed to process request")
		}
		projects = onlyVisible(projects, filter, func(p dbsqlc.Project) int64 { return int64(p.ID) })
		return ctx.JSON(fiber.Map{
			"projects": schema.NewProjectResponseList(projects),
		})
	}
}

// SearchProjects godoc
//
//	@ID				SearchProjects
//	@Summary		Search for a Project
//	@Description	Search for a Project
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	schema.ProjectListResponse
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/query [get]
func SearchProjects(projectService services.ProjectService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(q *fiber.Ctx) error {
		keyword := q.Query("keyword", "")
		if keyword == "" {
			return problemdetail.BadRequest(q, "missing keyword parameter")
		}

		projects, err := projectService.Search(q.Context(), keyword)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Error("project not found", "error", err)
				return problemdetail.ServerErrorProblem(q, "no project found")
			}
			logger.Error("error searching a project", "error", err)
			return problemdetail.ServerErrorProblem(q, "failed to search project")
		}
		filter, err := visibleProjects(q, accessService)
		if err != nil {
			logger.Error("failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(q, "failed to search project")
		}

		return q.JSON(onlyVisible(projects, filter, func(p dbsqlc.Project) int64 { return int64(p.ID) }))
	}
}

// GetOneProject godoc
//
//	@ID				GetOneProject
//	@Summary		Get a single Project
//	@Description	Get a single Project
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	schema.ProjectResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID} [get]
func GetOneProject(projectService services.ProjectService) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID", 0)
		if err != nil || projectID <= 0 || projectID > math.MaxInt32 {
			return problemdetail.BadRequest(c, "failed to parse id from path")
		}
		// FindByID logs unexpected errors; a missing project is a normal 404.
		project, err := projectService.FindByID(c.UserContext(), int64(projectID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return problemdetail.NotFound(c, "project not found")
			}
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}
		return c.JSON(schema.NewProjectResponse(project, nil))
	}
}

// GetProjectTestCases godoc
//
//	@ID				GetProjectTestCases
//	@Summary		Get a single Project's test cases
//	@Description	Get a single Project's test cases
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Param			page		query		int		false	"Page number (1-based)"
//	@Param			pageSize	query		int		false	"Page size"
//	@Param			sortBy		query		string	false	"Sort field (created_at, updated_at, code, title, kind, is_draft)"
//	@Param			sortOrder	query		string	false	"Sort order (asc, desc)"
//	@Param			search		query		string	false	"Search query (matches code, title, description, feature_or_module)"
//	@Param			kind		query		string	false	"Filter by kind"
//	@Param			isDraft		query		bool	false	"Filter by draft state"
//	@Success		200			{object}	schema.TestCaseListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-cases [get]
func GetProjectTestCases(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}

		page, err := strconv.Atoi(c.Query("page", "1"))
		if err != nil {
			return problemdetail.BadRequest(c, "invalid page parameter")
		}
		pageSize, err := strconv.Atoi(c.Query("pageSize", "10"))
		if err != nil {
			return problemdetail.BadRequest(c, "invalid pageSize parameter")
		}
		sortBy := c.Query("sortBy", "created_at")
		sortOrder := c.Query("sortOrder", "desc")
		search := strings.TrimSpace(c.Query("search", ""))
		kind := strings.TrimSpace(c.Query("kind", ""))
		isDraftParam := strings.TrimSpace(c.Query("isDraft", ""))
		var isDraft *bool
		if isDraftParam != "" {
			val, err := strconv.ParseBool(isDraftParam)
			if err != nil {
				return problemdetail.BadRequest(c, "invalid isDraft parameter")
			}
			isDraft = &val
		}

		testCases, total, err := testCaseService.FindAllByProjectIDPaged(context.Background(), projectID, services.TestCaseQueryParams{
			Page:      page,
			PageSize:  pageSize,
			SortBy:    sortBy,
			SortOrder: sortOrder,
			Search:    search,
			Kind:      kind,
			IsDraft:   isDraft,
		})
		if err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to fetch test cases for project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(schema.TestCaseListResponse{
			TestCases: schema.NewTestCaseResponseList(testCases),
			Pagination: &schema.Pagination{
				Total:    total,
				Page:     page,
				PageSize: pageSize,
			},
		})
	}
}

// GetProjectTestPlans godoc
//
//	@ID				GetProjectTestPlans
//	@Summary		Get a single Project's test plans
//	@Description	Get a single Project's test plans
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	schema.TestPlanListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-plans [get]
func GetProjectTestPlans(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		testPlans, err := testPlanService.FindAllByProjectID(context.Background(), projectID)
		if err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to fetch test plans for project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(schema.TestPlanListResponse{
			TestPlans: testPlans,
		})
	}
}

// GetProjectTestRuns godoc
//
//	@ID				GetProjectTestRuns
//	@Summary		Get a single Project's test runs
//	@Description	Get a single Project's test runs
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	schema.TestRunListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-runs [get]
func GetProjectTestRuns(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		testPlans, err := testRunService.FindAllByProjectID(context.Background(), projectID)
		if err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to fetch test cases for project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(fiber.Map{
			"test_plans": testPlans,
		})
	}
}

// CreateProject godoc
//
//	@ID				CreateProject
//	@Summary		Create a Project
//	@Description	Create a Project
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.NewProjectRequest	true	"Project Creation data"
//	@Success		200		{object}	schema.ProjectResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects [post]
func CreateProject(projectService services.ProjectService, testPlanService services.TestPlanService, platform *config.PlatformConfiguration, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		var request schema.NewProjectRequest
		_, err := common.ParseBodyThenValidate(ctx, &request)
		if err != nil {
			return problemdetail.ValidationErrors(ctx, "invalid data in the request", err)
		}

		request.ProjectOwnerID = authutil.GetAuthUserID(ctx)

		project, err := projectService.Create(ctx.Context(), &request)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrNotFound):
				return problemdetail.NotFound(ctx, "organization not found")
			case errors.Is(err, services.ErrForbidden):
				return problemdetail.Forbidden(ctx, "your role does not allow creating projects in this organization")
			}
			logger.Error(loggedmodule.ApiProjects, "failed to create project", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to process request")
		}

		if platform.CreateDefaultTestPlan {
			logger.Info("projectsv1", "creating a new default Test Plan to get projects ")
			newDefaultTestPlan := &schema.CreateTestPlan{
				ProjectID:      int64(project.ID),
				Kind:           string(dbsqlc.TestKindGeneral),
				Description:    "Default -- Ongoing Testing",
				StartAt:        time.Now(),
				ScheduledEndAt: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC),
				AssignedToID:   int64(project.OwnerUserID),
				CreatedByID:    int64(project.OwnerUserID),
				UpdatedByID:    int64(project.OwnerUserID),
				PlannedTests:   []schema.TestCaseAssignment{},
			}

			_, err = testPlanService.Create(context.Background(), newDefaultTestPlan)
			if err != nil {
				logger.Error(loggedmodule.ApiProjects, "failed to create a default test plan for project", "projectID", project.ID, "error", err)
			}
		}

		return ctx.JSON(fiber.Map{
			"project": schema.NewProjectResponse(project, nil), // TODO: fetch owner
		})
	}
}

// UpdateProject godoc
//
//	@ID				UpdateProject
//	@Summary		Update a Project
//	@Description	Update a Project
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string		true	"Project ID"
//	@Param			request		body		schema.UpdateProjectRequest	true	"Project Update data"
//	@Success		200			{object}	schema.ProjectResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID} [post]
func UpdateProject(projectService services.ProjectService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.UpdateProjectRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid datat in request", err)
			}
			logger.Error("projectsv1", "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}
		// The path names the project the caller was authorized for; an ID in
		// the body must not redirect the update to another project
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		request.ID = projectID

		_, err = projectService.Update(c.Context(), *request)
		if err != nil {
			logger.Error("projectsv1", "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(fiber.Map{
			"message": "Project updated successfully",
		})

	}
}

// ImportProject godoc
//
//	@ID				ImportProject
//	@Summary		Import Projects from some source
//	@Description	Import Projects from some source
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.ImportProjectRequest	true	"Import Specification"
//	@Success		200		{object}	schema.ProjectListResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/import [post]
func ImportProject(projectService services.ProjectService) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return problemdetail.NotImplemented(c, "failed to import Project")
	}
}

// DeleteProject godoc
//
//	@ID				DeleteProject
//	@Summary		Delete a Project
//	@Description	Delete a Project
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	map[string]string	"Success message"
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID} [delete]
func DeleteProject(projectService services.ProjectService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectIDParam := c.Params("projectID")
		projectID, err := strconv.Atoi(projectIDParam)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to parse projectID data in request")
		}

		err = projectService.DeleteProject(c.Context(), int64(projectID))
		if err != nil {
			logger.Error("projectsv1", "failed to delete project", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}
		return c.JSON(fiber.Map{
			"message":   "Project deleted successfully",
			"projectID": projectID,
		})
	}
}

// GetProjectTesters godoc
//
//	@ID				GetProjectTesters
//	@Summary		Get all Testers for a specific Project
//	@Description	Get all Testers for a specific Project
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int	true	"The project ID"
//	@Success		200			{object}	schema.TesterListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/testers [get]
func GetProjectTesters(projectService services.ProjectService, testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID", 0)
		if err != nil {
			return problemdetail.BadRequest(c, "invalid project id")
		}
		testers, err := testerService.FindByProjectID(context.Background(), int64(projectID))
		if err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to fetch testers for project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch testers")
		}
		return c.JSON(fiber.Map{
			"testers": testers,
		})
	}
}

// AssignTesters godoc
//
// @ID AssignTesters
// @Summary Assign testers to a project
// @Description Assign multiple testers to a project
// @Tags projects
// @Accept json
// @Produce json
// @Param projectID path int true "Project ID"
// @Param request body schema.BulkAssignTesters true "Bulk assign testers request"
// @Success 200 {object} map[string]string "Success message"
// @Failure 400 {object} problemdetail.ProblemDetail "Invalid request"
// @Failure 500 {object} problemdetail.ProblemDetail "Server error"
// @Router /v1/projects/{projectID}/testers/assign [post]
func AssignTesters(testerService services.TesterService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}

		var request schema.BulkAssignTesters
		_, err = common.ParseBodyThenValidate(c, &request)
		if err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}

		if err := testerService.AssignBulk(context.Background(), projectID, &request); err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to assign testers to project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to assign testers")
		}

		return c.JSON(fiber.Map{
			"message": "Testers assigned successfully",
		})
	}
}

// ArchiveProject godoc
//
//	@ID             ArchiveProject
//	@Summary        Archive a Project
//	@Description    Mark a project as archived (inactive) without deleting it
//	@Tags           projects
//	@Accept         json
//	@Produce        json
//	@Param          projectID   path        int true    "Project ID"
//	@Success        200         {object}    schema.ProjectResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/projects/{projectID}/archive [post]
func ArchiveProject(projectService services.ProjectService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		if err := projectService.ArchiveProject(c.Context(), projectID); err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to archive project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to archive project")
		}

		return c.JSON(fiber.Map{
			"message": "Project archived successfully",
		})
	}
}

// UnarchiveProject godoc
//
//	@ID             UnarchiveProject
//	@Summary        Unarchive a Project
//	@Description    Restore a previously archived project back to active state
//	@Tags           projects
//	@Accept         json
//	@Produce        json
//	@Param          projectID   path        int true    "Project ID"
//	@Success        200         {object}    schema.ProjectResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/projects/{projectID}/unarchive [post]
func UnarchiveProject(projectService services.ProjectService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		if err := projectService.UnarchiveProject(c.Context(), projectID); err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to unarchive project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to unarchive project")
		}
		return c.JSON(fiber.Map{
			"message": "Project unarchived successfully",
		})
	}
}

// AddProjectTestCaseTemplate godoc
//
//	@ID				AddProjectTestCaseTemplate
//	@Summary	Add or update the test case template for a project
//	@Description	Add or update the test case template for a project. This template can be used as a default structure for test cases within the project.
//	@Tags		projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Param			request	body			schema.AddProjectTestCaseTemplateRequest	true	"Test case template data"
//	@Success		200			{object}	map[string]string
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-case-template [post]
func AddProjectTestCaseTemplate(projectService services.ProjectService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var request schema.AddProjectTestCaseTemplateRequest
		_, err := common.ParseBodyThenValidate(c, &request)
		if err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}

		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}

		if err := projectService.AddProjectTestCaseTemplate(c.Context(), projectID, request.TestCaseTemplate); err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to add test case template to project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to add test case template to project")
		}
		return c.JSON(fiber.Map{
			"message": "Test case template added successfully",
		})
	}
}

// GetProjectTestCaseTemplate godoc
//
//	@ID				GetProjectTestCaseTemplate
//	@Summary	Get the test case template for a project
//	@Description	Get the test case template for a project. This template can be used as a default structure for test cases within the project.
//	@Tags		projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int	true	"Project ID"
//	@Success		200			{object}	schema.ProjectTestCaseTemplateResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-case-template [get]
func GetProjectTestCaseTemplate(projectService services.ProjectService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}
		template, err := projectService.GetProjectTestCaseTemplate(c.Context(), projectID)
		if err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to get test case template for project", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to get test case template for project")
		}

		if template == nil {
			return c.JSON(schema.ProjectTestCaseTemplateResponse{
				TestCaseTemplate: "",
			})
		}
		return c.JSON(schema.ProjectTestCaseTemplateResponse{
			TestCaseTemplate: *template,
		})
	}
}

// UpdateAutomatedTesting godoc
//
//	@ID				UpdateAutomatedTesting
//	@Summary		Update project automated testing setting
//	@Description	Enable or disable automated testing capability for a project and configure supported runners
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		int		true	"Project ID"
//	@Param			request		body		schema.UpdateAutomatedTestingRequest	true	"Automated testing state"
//	@Success		200			{object}	map[string]string
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/automated-testing [post]
func UpdateAutomatedTesting(projectService services.ProjectService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := common.ParseIDFromCtx(c, "projectID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid parameter for projectID")
		}

		var request schema.UpdateAutomatedTestingRequest
		_, err = common.ParseBodyThenValidate(c, &request)
		if err != nil {
			return problemdetail.ValidationErrors(c, "invalid data in the request", err)
		}

		request.ProjectID = projectID

		err = projectService.UpdateAutomatedTesting(c.Context(), &request)
		if err != nil {
			logger.Error(loggedmodule.ApiProjects, "failed to update automated testing setting", "projectID", projectID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to update automated testing setting")
		}

		return c.JSON(fiber.Map{
			"message": "Automated testing setting updated successfully",
		})
	}
}
