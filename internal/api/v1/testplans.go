// Handlers for TestPlans endpoints
package v1

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/config"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// ListTestPlans godoc
//
//	@ID				ListTestPlans
//	@Summary		List all Test Plans
//	@Description	List all Test Plans
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	interface{}
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans [get]
func ListTestPlans(testPlanService services.TestPlanService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlans, err := testPlanService.FindAll(c.Context())
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "failed to fetch test plans", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch test plans")
		}
		filter, err := visibleProjects(c, accessService)
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch test plans")
		}
		testPlans = onlyVisible(testPlans, filter, func(p schema.TestPlanResponseItem) int64 { return int64(p.ProjectID) })
		return c.JSON(schema.TestPlanListResponse{
			TestPlans: testPlans,
		})
	}
}

// SearchTestPlans godoc
//
//	@ID				SearchTestPlans
//	@Summary		Search test plans
//	@Description	Search test plans
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			query	path		string	true	"query"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/query [get]
func SearchTestPlans(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := strconv.Atoi(c.Query("q"))
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "invalid parameter query", "error", err)
			return problemdetail.BadRequest(c, "invalid or missing projectID parameter in query")
		}
		testPlans, err := testPlanService.FindAllByProjectID(c.Context(), int64(projectID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return c.JSON(schema.TestPlanListResponse{})
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to find test plan", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to find a test plan")
		}
		return c.JSON(schema.TestPlanListResponse{
			TestPlans: testPlans,
		})
	}
}

// GetOneTestPlan godoc
//
//	@ID				GetOneTestPlan
//	@Summary		Get one Test Plan
//	@Description	Get one Test Plan
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		string	true	"Test Plan ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID} [get]
func GetOneTestPlan(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to parse id from path")
		}
		testPlan, err := testPlanService.GetOneTestPlan(c.Context(), int64(testPlanID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(testPlan)
	}

}

// GetTestPlanTestRuns godoc
//
//	@ID				GetTestPlanTestRuns
//	@Summary		List all test runs of a test plan
//	@Description	List all test runs of a test plan
//	@Tags			test-plans, test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		string	true	"Test Plan ID"
//	@Success		200			{object}	schema.TestRunListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/test-runs [get]
func GetTestPlanTestRuns(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to parse test plan id from path")
		}
		testRuns, err := testPlanService.FindAllByTestPlanID(c.Context(), int32(testPlanID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Info(loggedmodule.ApiTestPlans, "test run not found", "error", err)
				return c.JSON(schema.TestRunListResponse{})
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		responses := make([]schema.TestRunResponse, 0, len(testRuns))
		for _, tr := range testRuns {
			responses = append(responses, schema.NewTestRunResponseFromRow(tr))
		}
		return c.JSON(schema.TestRunListResponse{
			TestRuns: responses,
		})
	}
}

// GetTestPlanTesterProgress godoc
//
//	@ID				GetTestPlanTesterProgress
//	@Summary		Get the testing progress of each tester on a test plan
//	@Description	For each tester, the number of assigned test cases, how many they have tested (a result recorded at least once, by them or on their behalf) and how many of those the plan owner has reviewed (closed)
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		string	true	"Test Plan ID"
//	@Success		200			{object}	schema.TesterProgressListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/tester-progress [get]
func GetTestPlanTesterProgress(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "failed to parse test plan id from path")
		}
		progress, err := testPlanService.TesterProgress(c.Context(), int64(testPlanID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "failed to load tester progress", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to load tester progress")
		}
		return c.JSON(schema.TesterProgressListResponse{Testers: progress})
	}
}

// CreateTestPlan godoc
//
//	@ID				CreateTestPlan
//	@Summary		Create a new Test Plan
//	@Description	Create a new Test Plan
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.CreateTestPlan	true	"Create Test plan data"
//	@Success		200		{object}	interface{}
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans [post]
func CreateTestPlan(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {

		request := new(schema.CreateTestPlan)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		userID := authutil.GetAuthUserID(c)

		request.CreatedByID = userID
		request.AssignedToID = userID
		request.UpdatedByID = userID

		_, err := testPlanService.Create(context.Background(), request)
		if err != nil {
			if errors.Is(err, services.ErrModuleFrozen) || errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(fiber.Map{
			"message": "Test plan created",
		})
	}
}

// UpdateTestPlan godoc
//
//	@ID				UpdateTestPlan
//	@Summary		Update a Test Plan
//	@Description	Update a Test Plan's kind, description, environment and dates. Fields left out keep their current value. Complete or locked plans can't be changed.
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		int						true	"Test Plan ID"
//	@Param			request		body		schema.UpdateTestPlan	true	"Fields to change"
//	@Success		200			{object}	schema.TestPlanResponseItem
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID} [post]
func UpdateTestPlan(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid testPlanID in request")
		}

		request := new(schema.UpdateTestPlan)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		err = testPlanService.UpdateDetails(c.Context(), schema.UpdateTestPlanDetails{
			ID:             int64(testPlanID),
			UpdatedByID:    authutil.GetAuthUserID(c),
			Kind:           request.Kind,
			Description:    request.Description,
			EnvironmentID:  request.EnvironmentID,
			StartAt:        request.StartAt,
			ScheduledEndAt: request.ScheduledEndAt,
		})
		switch {
		case err == nil:
		case errors.Is(err, services.ErrNotFound):
			return problemdetail.NotFound(c, "test plan not found")
		case errors.Is(err, services.ErrTestPlanClosed):
			return problemdetail.Conflict(c, err.Error())
		case errors.Is(err, services.ErrTestPlanInvalidKind),
			errors.Is(err, services.ErrTestPlanEmptyDescription),
			errors.Is(err, services.ErrTestPlanEnvironment),
			errors.Is(err, services.ErrTestPlanEndBeforeStart):
			return problemdetail.BadRequest(c, err.Error())
		default:
			logger.Error(loggedmodule.ApiTestPlans, "failed to update test plan", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to update test plan")
		}

		updated, err := testPlanService.GetOneTestPlan(c.Context(), int64(testPlanID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "failed to load updated test plan", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to load updated test plan")
		}
		return c.JSON(updated)
	}
}

// DeleteTestPlan godoc
//
//	@ID				DeleteTestPlan
//	@Summary		Delete a Test Plan
//	@Description	Delete a Test Plan
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		string	true	"Test Plan ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID} [delete]
func DeleteTestPlan(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, _ := c.ParamsInt("testPlanID", 0)
		err := testPlanService.DeleteByID(context.Background(), int64(testPlanID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "failed to delete test plan", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}
		return c.JSON(fiber.Map{
			"message":    "test plan deleted",
			"testPlanID": testPlanID,
		})
	}
}

// AssignTestsToPlan godoc
//
//	@ID				AssignTestsToPlan
//	@Summary		Assign a test to a plan
//	@Description	Assign a test to a plan
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		string	true	"testPlanID"
//	@Param			request	body	schema.AssignTestsToPlanRequest		true	"testPlanID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/test-cases [post]
func AssignTestsToPlan(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.AssignTestsToPlanRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		planID, _ := common.ParseIDFromCtx(c, "testPlanID")
		if request.PlanID != planID {
			return problemdetail.BadRequest(c, "plan_id in request body and param do not match")
		}
		if len(request.PlannedTests) == 0 && request.AllTestCases == nil {
			return problemdetail.BadRequest(c, "either planned_tests or all_test_cases is required")
		}

		_, err := testPlanService.AddTestCaseToPlan(context.Background(), request)
		if err != nil {
			if errors.Is(err, services.ErrTestPlanLocked) {
				return problemdetail.Conflict(c, err.Error())
			}
			if errors.Is(err, services.ErrModuleFrozen) || errors.Is(err, services.ErrTestCaseDraft) || errors.Is(err, services.ErrTestPlanProjectMismatch) {
				return problemdetail.BadRequest(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(fiber.Map{
			"message": "Test cases created and assigned",
		})
	}
}

// GetTestPlanTestCases godoc
//
//	@ID				GetTestPlanTestCases
//	@Summary		List all tests of a test plan
//	@Description	List all tests of a test plan
//	@Tags			test-cases, test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		int	true	"Test Plan ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/test-cases [get]
func GetTestPlanTestCases(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID == 0 {
			return problemdetail.BadRequest(c, "invalid testPlanID in request")
		}

		testCases, err := testCaseService.FindAllByTestPlanID(c.Context(), int64(testPlanID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Info(loggedmodule.ApiTestPlans, "test run not found", "error", err)
				return c.JSON(schema.TestCaseListResponse{})
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(testCases)
	}
}

// CloseTestPlan godoc
//
//	@ID				CloseTestPlan
//	@Summary		Close a Test Plan
//	@Description	Closes and locks a Test Plan and generates its report. The plan stays closed if the report fails, then report is empty and the report can be generated from the project reports. Open test runs stop the plan from closing unless close_open_test_runs is set, then they are closed along with the plan, including failed ones and ones still waiting for a result
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		int							true	"Test Plan ID"
//	@Param			request		body		schema.CloseTestPlanRequest	false	"Close options"
//	@Success		200			{object}	schema.CloseTestPlanResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/close [post]
func CloseTestPlan(testPlanSevice services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid testPlanID in request")
		}

		// The body is optional, without one open test runs stop the plan from closing
		var request schema.CloseTestPlanRequest
		if len(c.Body()) > 0 {
			if err := c.BodyParser(&request); err != nil {
				return problemdetail.BadRequest(c, "invalid request body")
			}
		}

		report, err := testPlanSevice.CloseTestPlan(c.Context(), int32(testPlanID), request.CloseOpenTestRuns)
		switch {
		case err == nil:
			response := schema.NewReportResponse(*report)
			return c.JSON(schema.CloseTestPlanResponse{
				Message: "Test plan closed and its report generated",
				Report:  &response,
			})
		case errors.Is(err, services.ErrTestPlanReportFailed):
			logger.Error(loggedmodule.ApiTestPlans, "test plan closed without a report", "testPlanID", testPlanID, "error", err)
			return c.JSON(schema.CloseTestPlanResponse{
				Message: services.ErrTestPlanReportFailed.Error(),
			})
		case errors.Is(err, services.ErrNotFound):
			return problemdetail.NotFound(c, "test plan not found")
		case errors.Is(err, services.ErrTestPlanAlreadyClosed), errors.Is(err, services.ErrTestPlanHasPendingRuns):
			return problemdetail.BadRequest(c, err.Error())
		default:
			logger.Error(loggedmodule.ApiTestPlans, "failed to close test plan", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to close test plan")
		}
	}
}

// ReopenTestPlan godoc
//
//	@ID				ReopenTestPlan
//	@Summary		Reopen a closed Test Plan
//	@Description	Unlocks a closed Test Plan so it can be changed again. Only the plan creator, the project owner or a super admin can reopen it. Its reports are kept
//	@Tags			test-plans
//	@Produce		json
//	@Param			testPlanID	path		int	true	"Test Plan ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		403			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/reopen [post]
func ReopenTestPlan(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid testPlanID in request")
		}

		err = testPlanService.ReopenTestPlan(c.Context(), int64(testPlanID), authutil.GetAuthUserID(c))
		switch {
		case err == nil:
			return c.JSON(fiber.Map{"message": "Test plan reopened"})
		case errors.Is(err, services.ErrNotFound):
			return problemdetail.NotFound(c, "test plan not found")
		case errors.Is(err, services.ErrTestPlanReopenForbidden):
			return problemdetail.Forbidden(c, err.Error())
		case errors.Is(err, services.ErrTestPlanNotClosedYet):
			return problemdetail.BadRequest(c, err.Error())
		default:
			logger.Error(loggedmodule.ApiTestPlans, "failed to reopen test plan", "testPlanID", testPlanID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to reopen test plan")
		}
	}
}

// ChangeEnvironment godoc
//
//	@ID				ChangeEnvironment
//	@Summary		Change environment of a Test Plan
//	@Description	Change environment of a Test Plan
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		string	true	"Test Plan ID"
//	@Param			request	body		schema.ChangeEnvironmentRequest	true	"Environment change payload"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/environment [post]
func ChangeEnvironment(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.ChangeEnvironmentRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid testPlaID in request")
		}

		err = testPlanService.ChangeEnvironment(c.Context(), int64(testPlanID), request.EnvironmentID)
		if err != nil {
			if errors.Is(err, services.ErrTestPlanLocked) {
				return problemdetail.Conflict(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to update environment", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to update environment")
		}

		return c.JSON(fiber.Map{
			"message": "Environment updated successfully",
		})
	}
}

// UpdateTestPlanCaseUrgency godoc
//
//	@ID				UpdateTestPlanCaseUrgency
//	@Summary		Set the urgency of a Test Case within a Test Plan
//	@Description	Set the urgency (low, medium, high, urgent) of a Test Case within a Test Plan
//	@Tags			test-plans
//	@Accept			json
//	@Produce		json
//	@Param			testPlanID	path		string									true	"Test Plan ID"
//	@Param			testCaseID	path		string									true	"Test Case ID"
//	@Param			request		body		schema.UpdateTestPlanCaseUrgencyRequest	true	"Urgency payload"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		404			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-plans/{testPlanID}/test-cases/{testCaseID}/urgency [post]
func UpdateTestPlanCaseUrgency(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.UpdateTestPlanCaseUrgencyRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid testPlanID in request")
		}

		err = testPlanService.UpdateTestCaseUrgency(c.Context(), int64(testPlanID), c.Params("testCaseID"), request.Urgency)
		if err != nil {
			if errors.Is(err, services.ErrTestPlanLocked) {
				return problemdetail.Conflict(c, err.Error())
			}
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(c, "test case is not part of this test plan")
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to update urgency", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to update urgency")
		}

		return c.JSON(fiber.Map{
			"message": "Urgency updated successfully",
		})
	}
}

// ListTestPlanComments godoc
//
// @ID      ListTestPlanComments
// @Summary List comments for a test plan, newest first
// @Description Pages over top-level comments; each comment includes all of its replies.
// @Tags    test-plans, comments
// @Produce json
// @Param   testPlanID path int true "Test Plan ID"
// @Param   page       query int false "Page number (1-based)"
// @Param   pageSize   query int false "Top-level comments per page (default 10, max 50)"
// @Success 200 {object} schema.CommentListResponse
// @Failure 400 {object} problemdetail.ProblemDetail
// @Failure 500 {object} problemdetail.ProblemDetail
// @Router  /v1/test-plans/{testPlanID}/comments [get]
func ListTestPlanComments(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		planID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || planID <= 0 {
			return problemdetail.BadRequest(c, "invalid testPlanID")
		}
		page := max(c.QueryInt("page", 1), 1)
		pageSize := min(max(c.QueryInt("pageSize", 10), 1), 50)

		comments, total, err := testPlanService.ListComments(c.Context(), int64(planID), int32(pageSize), int32((page-1)*pageSize))
		if err != nil {
			logger.Error(loggedmodule.ApiTestPlans, "failed to list comments", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to list comments")
		}
		return c.JSON(schema.CommentListResponse{
			Comments: comments,
			Pagination: &schema.Pagination{
				Page:     page,
				PageSize: pageSize,
				Total:    total,
			},
		})
	}
}

// CreateTestPlanComment godoc
//
// @ID      CreateTestPlanComment
// @Summary Add a new comment to a test plan
// @Tags    test-plans, comments
// @Accept  json
// @Produce json
// @Param   testPlanID path int true "Test Plan ID"
// @Param   request body schema.CreateComment true "Comment payload"
// @Success 200 {object} schema.CommentResponseItem
// @Failure 400 {object} problemdetail.ProblemDetail
// @Failure 500 {object} problemdetail.ProblemDetail
// @Router  /v1/test-plans/{testPlanID}/comments [post]
func CreateTestPlanComment(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		req := new(schema.CreateComment)
		if validationErrors, err := common.ParseBodyThenValidate(c, req); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data", err)
			}
			return problemdetail.BadRequest(c, "failed to parse request")
		}

		// The route is what was authorized, so it is the only source of the plan ID
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid test plan ID")
		}
		if req.TestPlanID != 0 && req.TestPlanID != int64(testPlanID) {
			return problemdetail.BadRequest(c, "test_plan_id in request body and param do not match")
		}
		req.TestPlanID = int64(testPlanID)

		// Comments are always posted as the signed-in user
		req.UserID = authutil.GetAuthUserID(c)

		if strings.TrimSpace(req.Content) == "" && len(req.AttachmentIDs) == 0 {
			return problemdetail.BadRequest(c, "a comment needs either content or attachments")
		}

		// Verify that the test plan exists before proceeding
		if _, err := testPlanService.GetOneTestPlan(c.Context(), req.TestPlanID); err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(c, "test plan not found")
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to fetch test plan", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to verify test plan existence")
		}

		comment, err := testPlanService.CreateComment(c.Context(), req)
		if err != nil {
			if errors.Is(err, services.ErrParentCommentNotOnPlan) {
				return problemdetail.BadRequest(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to create comment", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to create comment")
		}

		return c.JSON(comment)
	}
}

// UpdateTestPlanComment godoc
//
// @ID      UpdateTestPlanComment
// @Summary Edit a comment on a test plan
// @Description Only the author can edit a comment. attachment_ids lists every attachment the comment keeps: existing ones left out are deleted, newly uploaded ones are added.
// @Tags    test-plans, comments
// @Accept  json
// @Produce json
// @Param   testPlanID path int true "Test Plan ID"
// @Param   commentID  path string true "Comment ID"
// @Param   request body schema.UpdateComment true "Comment payload"
// @Success 200 {object} schema.CommentResponseItem
// @Failure 400 {object} problemdetail.ProblemDetail
// @Failure 403 {object} problemdetail.ProblemDetail
// @Failure 404 {object} problemdetail.ProblemDetail
// @Failure 500 {object} problemdetail.ProblemDetail
// @Router  /v1/test-plans/{testPlanID}/comments/{commentID} [put]
func UpdateTestPlanComment(testPlanService services.TestPlanService, storage config.StorageConfiguration, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		req := new(schema.UpdateComment)
		if validationErrors, err := common.ParseBodyThenValidate(c, req); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data", err)
			}
			return problemdetail.BadRequest(c, "failed to parse request")
		}
		if strings.TrimSpace(req.Content) == "" && len(req.AttachmentIDs) == 0 {
			return problemdetail.BadRequest(c, "a comment needs either content or attachments")
		}

		testPlanID, err := c.ParamsInt("testPlanID")
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid test plan ID")
		}
		req.TestPlanID = int64(testPlanID)
		req.CommentID = c.Params("commentID")
		// Comments can only be edited by the person who wrote them
		req.UserID = authutil.GetAuthUserID(c)

		comment, removedPaths, err := testPlanService.UpdateComment(c.Context(), req)
		removeCommentAttachmentFiles(storage, removedPaths, logger)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrNotFound):
				return problemdetail.NotFound(c, "comment not found")
			case errors.Is(err, services.ErrForbidden):
				return problemdetail.Forbidden(c, "you can only edit your own comments")
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to update comment", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to update comment")
		}
		return c.JSON(comment)
	}
}

// SetTestPlanCommentReaction godoc
//
// @ID      SetTestPlanCommentReaction
// @Summary React to a comment with an emoji
// @Description Each person has one reaction per comment; reacting again replaces it.
// @Tags    test-plans, comments
// @Accept  json
// @Produce json
// @Param   testPlanID path int true "Test Plan ID"
// @Param   commentID  path string true "Comment ID"
// @Param   request body schema.SetCommentReaction true "Reaction payload"
// @Success 200 {array} schema.CommentReaction
// @Failure 400 {object} problemdetail.ProblemDetail
// @Failure 404 {object} problemdetail.ProblemDetail
// @Failure 500 {object} problemdetail.ProblemDetail
// @Router  /v1/test-plans/{testPlanID}/comments/{commentID}/reaction [put]
func SetTestPlanCommentReaction(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		req := new(schema.SetCommentReaction)
		if validationErrors, err := common.ParseBodyThenValidate(c, req); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data", err)
			}
			return problemdetail.BadRequest(c, "failed to parse request")
		}
		testPlanID, err := c.ParamsInt("testPlanID")
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid test plan ID")
		}

		reactions, err := testPlanService.SetCommentReaction(c.Context(), int64(testPlanID), c.Params("commentID"), authutil.GetAuthUserID(c), req.Emoji)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrInvalidReaction):
				return problemdetail.BadRequest(c, err.Error())
			case errors.Is(err, services.ErrNotFound):
				return problemdetail.NotFound(c, "comment not found")
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to set comment reaction", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to react to comment")
		}
		return c.JSON(nonNilReactions(reactions))
	}
}

// RemoveTestPlanCommentReaction godoc
//
// @ID      RemoveTestPlanCommentReaction
// @Summary Remove your reaction from a comment
// @Tags    test-plans, comments
// @Produce json
// @Param   testPlanID path int true "Test Plan ID"
// @Param   commentID  path string true "Comment ID"
// @Success 200 {array} schema.CommentReaction
// @Failure 400 {object} problemdetail.ProblemDetail
// @Failure 404 {object} problemdetail.ProblemDetail
// @Failure 500 {object} problemdetail.ProblemDetail
// @Router  /v1/test-plans/{testPlanID}/comments/{commentID}/reaction [delete]
func RemoveTestPlanCommentReaction(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID")
		if err != nil || testPlanID <= 0 {
			return problemdetail.BadRequest(c, "invalid test plan ID")
		}

		reactions, err := testPlanService.RemoveCommentReaction(c.Context(), int64(testPlanID), c.Params("commentID"), authutil.GetAuthUserID(c))
		if err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(c, "comment not found")
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to remove comment reaction", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to remove reaction")
		}
		return c.JSON(nonNilReactions(reactions))
	}
}

// nonNilReactions makes an empty reaction list encode as [] rather than null
func nonNilReactions(reactions []schema.CommentReaction) []schema.CommentReaction {
	if reactions == nil {
		return []schema.CommentReaction{}
	}
	return reactions
}

// DeleteTestPlanComment godoc
//
// @ID      DeleteTestPlanComment
// @Summary Delete a comment from a test plan
// @Tags    test-plans, comments
// @Produce json
// @Param   testPlanID path int true "Test Plan ID"
// @Param   commentID  path string true "Comment ID"
// @Success 200 {object} interface{}
// @Failure 400 {object} problemdetail.ProblemDetail
// @Failure 403 {object} problemdetail.ProblemDetail
// @Failure 404 {object} problemdetail.ProblemDetail
// @Failure 500 {object} problemdetail.ProblemDetail
// @Router  /v1/test-plans/{testPlanID}/comments/{commentID} [delete]
func DeleteTestPlanComment(testPlanService services.TestPlanService, storage config.StorageConfiguration, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid testPlanID")
		}
		// comment.moderate removes anyone's comment; everyone else only their own
		access, _ := projectAccessFrom(c)
		canModerate := access != nil && access.Has(services.PermCommentModerate)
		attachmentPaths, err := testPlanService.DeleteComment(c.Context(), int64(testPlanID), c.Params("commentID"), authutil.GetAuthUserID(c), canModerate)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrNotFound):
				return problemdetail.NotFound(c, "comment not found")
			case errors.Is(err, services.ErrForbidden):
				return problemdetail.Forbidden(c, "you can only delete your own comments")
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to delete comment", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to delete comment")
		}
		removeCommentAttachmentFiles(storage, attachmentPaths, logger)
		return c.JSON(fiber.Map{"message": "comment deleted"})
	}
}

// ConvertCommentToTestCase godoc
//
// @ID      ConvertCommentToTestCase
// @Summary Convert a comment into a test case
// @Tags    test-plans, comments, test-cases
// @Produce json
// @Param   testPlanID path int true "Test Plan ID"
// @Param   commentID  path string true "Comment ID"
// @Success 200 {object} interface{}
// @Failure 400 {object} problemdetail.ProblemDetail
// @Failure 404 {object} problemdetail.ProblemDetail
// @Failure 500 {object} problemdetail.ProblemDetail
// @Router  /v1/test-plans/{testPlanID}/comments/{commentID}/convert [post]
func ConvertCommentToTestCase(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID")
		if err != nil {
			return problemdetail.BadRequest(c, "invalid testPlanID")
		}
		newID, err := testPlanService.ConvertCommentToTestCase(c.Context(), int64(testPlanID), c.Params("commentID"))
		if err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(c, "comment not found")
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to convert comment", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to convert comment")
		}
		return c.JSON(fiber.Map{"message": "converted to test case", "test_case_id": newID})
	}
}

func BatchAssignTestCasesToPlan(testPlanService services.TestPlanService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.BatchAssignTestCasesToPlanRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		planID, _ := common.ParseIDFromCtx(c, "testPlanID")
		if request.PlanID != planID {
			return problemdetail.BadRequest(c, "plan_id in request body and param do not match")
		}

		_, err := testPlanService.BatchAssignTestCasesToPlan(c.Context(), request)
		if err != nil {
			if errors.Is(err, services.ErrTestPlanLocked) {
				return problemdetail.Conflict(c, err.Error())
			}
			if errors.Is(err, services.ErrModuleFrozen) || errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(fiber.Map{
			"message": "Test cases created and assigned",
		})
	}
}
