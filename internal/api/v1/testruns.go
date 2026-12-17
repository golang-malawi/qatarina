// Handlers for TestRuns endpoints
package v1

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/config"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/runnerclient"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// ListTestRuns godoc
//
//	@ID				ListTestRuns
//	@Summary		List Test Runs
//	@Description	List Test Runs
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	interface{}
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs [get]
func ListTestRuns(testRunService services.TestRunService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testRuns, err := testRunService.FindAll(context.Background())
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to list test runs")
			return problemdetail.ServerErrorProblem(c, "failed to fetch test runs")
		}
		filter, err := visibleProjects(c, accessService)
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch test runs")
		}
		testRuns = onlyVisible(testRuns, filter, func(r dbsqlc.TestRun) int64 { return int64(r.ProjectID) })
		return c.JSON(fiber.Map{
			"test_runs": testRuns,
		})
	}
}

// SearchTestRuns godoc
//
//	@ID				SearchTestRuns
//	@Summary		Search for Test Runs
//	@Description	Search for Test Runs
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	interface{}
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/query [get]
func SearchTestRuns(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := strconv.Atoi(c.Query("q"))
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "invalid parameter query", "error", err)
			return problemdetail.BadRequest(c, "invalid or missing projectID parameter in query")
		}

		testRun, err := testRunService.FindAllByProjectID(c.Context(), int64(projectID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Info(loggedmodule.ApiTestRuns, "test run not found", "error", err)
				return c.JSON(schema.TestPlanListResponse{})
			}
			logger.Error(loggedmodule.ApiTestRuns, "failed to find test run", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to find a test run")
		}

		return c.JSON(testRun)
	}
}

// GetOneTestRun godoc
//
//	@ID				GetOneTestRun
//	@Summary		Get one Test Run
//	@Description	Get one Test Run
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testRunID	path		string	true	"Test Run ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/{testRunID} [get]
func GetOneTestRun(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testRunID := c.Params("testRunID")
		testRun, err := testRunService.GetOneTestRun(c.Context(), testRunID)
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to get a test run", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(testRun)
	}
}

// CreateTestRun godoc
//
//	@ID				CreateTestRun
//	@Summary		Create a new Test Run
//	@Description	Create a new Test Run. Optional: provide feedback (actual_result, result_state) to record results immediately (GitHub Actions-like workflow)
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.TestRunRequest	true	"Test Run data (feedback fields optional)"
//	@Success		200		{object}	interface{}
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs [post]
func CreateTestRun(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.TestRunRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error(loggedmodule.ApiTestRuns, "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")

		}

		testRun, err := testRunService.Create(c.Context(), request)
		if err != nil {
			if errors.Is(err, services.ErrTestPlanLocked) || errors.Is(err, services.ErrTestCaseClosed) {
				return problemdetail.Conflict(c, err.Error())
			}
			if errors.Is(err, services.ErrModuleFrozen) || errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestRuns, "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(schema.NewTestRunResponseFromEntity(testRun))
	}
}

// UpdateTestRun godoc
//
//	@ID				UpdateTestRun
//	@Summary		Update a Test Run
//	@Description	Update a Test Run
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testRunID	path		string		true	"Test Run ID"
//	@Param			request		body		interface{}	true	"Test Run update data"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/{testRunID} [post]
func UpdateTestRun(testRunService services.TestRunService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testRunID := c.Params("testRunID", "")
		request := new(schema.UpdateTestRunRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid test run update", err)
			}
			return problemdetail.BadRequest(c, "failed to parse test run update")
		}

		testRun, err := testRunService.GetOneTestRun(c.Context(), testRunID)
		if err != nil {
			return problemdetail.NotFound(c, "test run not found")
		}
		userID := authutil.GetAuthUserID(c)
		submitter := testRun.TestedByID.Valid && int64(testRun.TestedByID.Int32) == userID
		if testRun.AssignedToID.Valid && int64(testRun.AssignedToID.Int32) == userID {
			submitter = true
		}
		changesClosedState := request.IsClosed != nil
		isClosed := testRun.IsClosed.Valid && testRun.IsClosed.Bool
		hasExecutorPermission := false
		if changesClosedState || isClosed || !submitter {
			if _, err := accessService.Authorize(c.Context(), userID, int64(testRun.ProjectID), services.PermTestRunExecute); err != nil {
				return problemdetail.Forbidden(c, "you cannot edit this test run")
			}
			hasExecutorPermission = true
		}
		if isClosed && !hasExecutorPermission {
			return problemdetail.Forbidden(c, "you cannot edit a closed test run")
		}

		testedByID := int32(0)
		if testRun.TestedByID.Valid {
			testedByID = testRun.TestedByID.Int32
		}
		assignedToID := int32(0)
		if testRun.AssignedToID.Valid {
			assignedToID = testRun.AssignedToID.Int32
		}
		updated, err := testRunService.Update(c.Context(), testRunID, request, services.TestRunUpdateGrant{
			UserID:               userID,
			TestedByID:           testedByID,
			AssignedToID:         assignedToID,
			HasExecutePermission: hasExecutorPermission,
		})
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to update test run", "testRunID", testRunID, "error", err)
			if errors.Is(err, services.ErrTestPlanLocked) ||
				errors.Is(err, services.ErrTestRunGrantChanged) ||
				errors.Is(err, services.ErrTestRunClosed) {
				return problemdetail.Conflict(c, err.Error())
			}
			if errors.Is(err, services.ErrTestRunEnvironment) {
				return problemdetail.BadRequest(c, err.Error())
			}
			return problemdetail.ServerErrorProblem(c, "failed to update test run")
		}
		return c.JSON(schema.NewTestRunResponseFromEntity(updated))
	}
}

// DeleteTestRun godoc
//
//	@ID				DeleteTestRun
//	@Summary		Delete a Test Run
//	@Description	Delete a Test Run
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testRunID	path		string	true	"Test Run ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/{testRunID} [delete]
func DeleteTestRun(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testRunID := c.Params("testRunID", "")
		if testRunID == "" {
			return problemdetail.BadRequest(c, "invalid parameter in url for testRunID")
		}
		err := testRunService.DeleteByID(context.Background(), testRunID)
		if err != nil {
			if errors.Is(err, services.ErrTestPlanLocked) {
				return problemdetail.Conflict(c, err.Error())
			}
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}
		return c.JSON(fiber.Map{
			"message": "Test Run deleted successfully",
		})
	}
}

// CommitTestRun godoc
//
//	@ID				CommitTestRun
//	@Summary		Mark a Test Run as committed
//	@Description	Mark a Test Run as committed
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testRunID	path		string		true	"Test Run ID"
//	@Param			request		body		schema.CommitTestRunResult	true	"Test Run update data"
//	@Success		200			{object}	schema.CommitTestRunResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		409			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/{testRunID}/commit [post]
func CommitTestRun(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		request := new(schema.CommitTestRunResult)
		_, err := common.ParseBodyThenValidate(ctx, request)
		if err != nil {
			return problemdetail.ValidationErrors(ctx, "invalid data in the request", err)
		}

		testRunID := ctx.Params("testRunID", "")
		if request.TestRunID != testRunID {
			logger.Debug(loggedmodule.ApiTestRuns, "cannot to commit test-run with mismatching ids", "param", testRunID, "requestBodyID", request.TestRunID)
			return problemdetail.BadRequest(ctx, "'test_run_id' in request body and parameter does not match")
		}
		request.UserID = authutil.GetAuthUserID(ctx)

		testRun, resultID, err := testRunService.CommitWithResultID(context.Background(), request)
		if err != nil {
			if errors.Is(err, services.ErrInvalidSubmissionID) {
				return problemdetail.BadRequest(ctx, err.Error())
			}
			if errors.Is(err, services.ErrTestPlanLocked) || errors.Is(err, services.ErrTestRunClosed) || errors.Is(err, services.ErrTestCaseClosed) {
				return problemdetail.Conflict(ctx, err.Error())
			}
			if errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(ctx, err.Error())
			}
			logger.Error(loggedmodule.ApiTestRuns, "failed to commit test-run results", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to process request")
		}

		return ctx.JSON(schema.CommitTestRunResponse{
			TestRunResponse: schema.NewTestRunResponseFromEntity(testRun),
			ResultID:        resultID,
		})
	}
}

// RecordTestRunFeedback godoc
//
//	@ID				RecordTestRunFeedback
//	@Summary		Record feedback/results for a Test Run (GitHub Actions-like workflow)
//	@Description	Record test execution feedback with outcome (passed/failed). This transitions the test run from pending to completed status based on the provided feedback.
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testRunID	path		string		true	"Test Run ID"
//	@Param			request		body		schema.CommitTestRunResult	true	"Feedback data (actual_result, result_state, notes, etc.)"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/{testRunID}/feedback [post]
func RecordTestRunFeedback(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		request := new(schema.CommitTestRunResult)
		_, err := common.ParseBodyThenValidate(ctx, request)
		if err != nil {
			return problemdetail.ValidationErrors(ctx, "invalid feedback data", err)
		}

		testRunID := ctx.Params("testRunID", "")
		if request.TestRunID != testRunID {
			logger.Debug(loggedmodule.ApiTestRuns, "cannot record feedback with mismatching ids", "param", testRunID, "requestBodyID", request.TestRunID)
			return problemdetail.BadRequest(ctx, "'test_run_id' in request body and parameter does not match")
		}
		request.UserID = authutil.GetAuthUserID(ctx)

		testRun, err := testRunService.Commit(context.Background(), request)
		if err != nil {
			if errors.Is(err, services.ErrInvalidSubmissionID) {
				return problemdetail.BadRequest(ctx, err.Error())
			}
			if errors.Is(err, services.ErrTestPlanLocked) || errors.Is(err, services.ErrTestRunClosed) || errors.Is(err, services.ErrTestCaseClosed) {
				return problemdetail.Conflict(ctx, err.Error())
			}
			if errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(ctx, err.Error())
			}
			logger.Error(loggedmodule.ApiTestRuns, "failed to record feedback", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to record feedback")
		}

		return ctx.JSON(schema.NewTestRunResponseFromEntity(testRun))
	}
}

func CommitBulkTestRun(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		request := new(schema.BulkCommitTestResults)
		_, err := common.ParseBodyThenValidate(ctx, request)
		if err != nil {
			return problemdetail.ValidationErrors(ctx, "invalid data in the request", err)
		}
		request.UserID = authutil.GetAuthUserID(ctx)
		_, err = testRunService.CommitBulk(context.Background(), request)
		if err != nil {
			if errors.Is(err, services.ErrDuplicateTestRunInBulk) || errors.Is(err, services.ErrInvalidSubmissionID) {
				return problemdetail.BadRequest(ctx, err.Error())
			}
			if errors.Is(err, services.ErrTestPlanLocked) || errors.Is(err, services.ErrTestRunClosed) || errors.Is(err, services.ErrTestCaseClosed) {
				return problemdetail.Conflict(ctx, err.Error())
			}
			if errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(ctx, err.Error())
			}
			logger.Debug(loggedmodule.ApiTestRuns, "failed to commit bulk test results", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to process request")
		}
		return ctx.JSON(fiber.Map{
			"message": "Committed all test test results",
		})
	}
}

// ExecuteTestRun godoc
//
//	@ID				ExecuteTestRun
//	@Summary		Execute a Test Run
//	@Description	Execute a Test Run
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testRunID	path		string	true	"Test Run ID"
//	@Param			request	body		schema.ExecuteTestRunRequest	true	"Execution data"
//	@Success		200			{object}	schema.TestRunResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/{testRunID}/execute [post]
func ExecuteTestRun(testRunService services.TestRunService, testCaseService services.TestCaseService, logger logging.Logger, cfg *config.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		pathID := c.Params("testRunID")

		request := new(schema.ExecuteTestRunRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid execution data", err)
			}
			logger.Error(loggedmodule.ApiTestRuns, "failed to parse execution request", "error", err)
			return problemdetail.BadRequest(c, "failed to parse execution data")
		}

		if request.ID != "" && request.ID != pathID {
			return problemdetail.BadRequest(c, "path parameter and body ID do not match")
		}
		request.ID = pathID

		userID := authutil.GetAuthUserID(c)
		request.ExecutedBy = userID

		// Validation checks
		tr, err := testRunService.GetOneTestRun(c.Context(), pathID)
		if errors.Is(err, sql.ErrNoRows) {
			logger.Info(loggedmodule.ApiTestRuns, "test run not found", "testRunID", pathID)
			return problemdetail.BadRequest(c, "test run not found")
		}
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "db error fetching test run", "testRunID", pathID)
			return problemdetail.ServerErrorProblem(c, "error fetching test run")
		}

		if tr.IsClosed.Valid && tr.IsClosed.Bool {
			logger.Debug(loggedmodule.ApiTestRuns, "attempt to execute closed run", "testRunID", pathID)
			return problemdetail.BadRequest(c, "test run already closed")
		}

		if tr.AssignedToID.Int32 != 0 && tr.AssignedToID.Int32 != int32(userID) {
			return problemdetail.BadRequest(c, "cannot execute another user's test run")
		}

		// Check if test plan is active
		planActive, err := testRunService.IsTestPlanActive(c.Context(), int64(tr.TestPlanID.Int32))
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "db error fetching test plan", "testPlanID", tr.TestPlanID, "testRunID", pathID, "error", err)
			return problemdetail.ServerErrorProblem(c, "error fetching test plan")
		}
		if !planActive {
			return problemdetail.BadRequest(c, "test plan is closed")
		}

		// Check test case active
		caseActive, err := testRunService.IsTestCaseActive(c.Context(), tr.TestCaseID.String())
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "db error fetching test case", "testRunID", pathID, "error", err)
			return problemdetail.ServerErrorProblem(c, "error fetching test case")
		}
		if !caseActive {
			logger.Warn(loggedmodule.ApiTestRuns, "attempt to execute inactive test case", "testRunID", pathID, "testCaseID", tr.TestCaseID)
			return problemdetail.BadRequest(c, "test case is inactive")
		}

		// Build a run request for the runner
		runReq := &schema.TestRunRequest{
			ProjectID:    tr.ProjectID,
			TestPlanID:   tr.TestPlanID.Int32,
			TestCaseID:   tr.TestCaseID.String(),
			OwnerID:      tr.OwnerID,
			TestedByID:   int32(userID),
			AssignedToID: tr.AssignedToID.Int32,
			Code:         tr.Code,
		}

		// Pick the correct WebSocket URL based on runner type
		var wsURL string
		tc, err := testCaseService.FindByID(c.Context(), tr.TestCaseID.String())
		if err != nil {
			return problemdetail.ServerErrorProblem(c, "failed to fetch test case for runner info")
		}

		if !tc.Runner.Valid {
			return problemdetail.BadRequest(c, "runner not set for this test case")
		}

		switch tc.Runner.String {
		case "basi":
			wsURL = cfg.Runner.BasiWSURL
		case "playwright":
			wsURL = cfg.Runner.PlaywrightWSURL
		case "cypress":
			wsURL = cfg.Runner.CypressWSURL
		case "browseruse":
			wsURL = cfg.Runner.BrowserUseWSURL
		default:
			return problemdetail.BadRequest(c, "invalid runner specified")
		}

		// Stream execution and commit results
		err = runnerclient.StreamRunnerAndCommit(testRunService, pathID, runReq, wsURL, int64(userID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to stream runner", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to execute runner stream")
		}

		updatedRun, _ := testRunService.GetOneTestRun(c.Context(), pathID)
		return c.JSON(fiber.Map{
			"test_run": schema.NewTestRunResponseFromEntity(updatedRun),
		})
	}
}

// CloseTestRun godoc
//
//	@ID				CloseTestRun
//	@Summary		Close a Test Run
//	@Description	Close a Test Run
//	@Tags			test-runs
//	@Accept			json
//	@Produce		json
//	@Param			testRunID	path		string	true	"Test Run ID"
//	@Success		200			{object}	schema.TestRunResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-runs/{testRunID}/close [post]
func CloseTestRun(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testRunID := c.Params("testRunID", "")
		if testRunID == "" {
			return problemdetail.BadRequest(c, "missing testRunID")
		}
		tr, err := testRunService.CloseTestRun(c.Context(), testRunID)
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to close test run", "testRunID", testRunID, "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to close test run")
		}
		return c.JSON(fiber.Map{
			"test_run": schema.NewTestRunResponseFromEntity(tr),
		})
	}
}

func StreamTestRunLogs(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return websocket.New(func(c *websocket.Conn) {
		runID := c.Params("testRunID")
		// Subsribe to logs for this run
		ch, err := testRunService.SubscribeToLogs(runID)
		if err != nil {
			logger.Error("failed to subscribe to logs", "error", err)
			return
		}
		for msg := range ch {
			if err := c.WriteJSON(msg); err != nil {
				break
			}
		}
	})
}

// UploadAttachment godoc
//
//	@ID             UploadAttachment
//	@Summary        Upload an attachment for a Test Run Result
//	@Description    Upload a file attachment linked to a Test Run Result
//	@Tags           test-runs
//	@Accept         multipart/form-data
//	@Produce        json
//	@Param          resultID    path        string  true    "Test Run Result ID"
//	@Param          files        formData    file    true    "Attachment files(multiple allowed)"
//	@Success        200         {object}    schema.AttachmentResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/test-runs/{resultID}/attachments [post]
func UploadAttachment(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		resultID := c.Params("resultID", "")
		if resultID == "" {
			return problemdetail.BadRequest(c, "missing resultID")
		}

		form, err := c.MultipartForm()
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to parse multipart form", "error", err)
			return problemdetail.BadRequest(c, "failed to parse form data")
		}

		files := form.File["files"]
		if len(files) == 0 {
			return problemdetail.BadRequest(c, "missing file in request")
		}

		uploadedBy := authutil.GetAuthUserID(c)

		responses := make([]schema.AttachmentResponse, 0, len(files))
		var lastErr error

		for _, fileHeader := range files {
			file, err := fileHeader.Open()
			if err != nil {
				logger.Error(loggedmodule.ApiTestRuns, "failed to open uploaded file", "error", err)
				lastErr = err
				continue
			}

			attachmentReq := &schema.AttachmentRequest{
				FileName:    fileHeader.Filename,
				ContentType: fileHeader.Header.Get("Content-Type"),
				Size:        fileHeader.Size,
				Content:     file,
				UploadedBy:  uploadedBy,
			}

			resp, err := testRunService.SaveAttachment(c.Context(), resultID, uploadedBy, attachmentReq)
			file.Close()
			if err != nil {
				if errors.Is(err, services.ErrTestPlanLocked) {
					return problemdetail.Conflict(c, err.Error())
				}
				logger.Error(loggedmodule.ApiTestRuns, "failed to save attachment", "fileName", fileHeader.Filename, "error", err)
				lastErr = err
				continue
			}
			responses = append(responses, *resp)
		}

		// Report failure when nothing was saved instead of returning an empty 200
		if len(responses) == 0 && lastErr != nil {
			if errors.Is(lastErr, services.ErrNotFound) {
				return problemdetail.NotFound(c, "test run result not found")
			}
			return problemdetail.BadRequest(c, "failed to save attachment: "+lastErr.Error())
		}

		return c.JSON(responses)
	}
}

// ListAttachments godoc
//
//	@ID             ListAttachments
//	@Summary        List attachments for a Test Run Result
//	@Description    List all file attachments linked to a Test Run Result
//	@Tags           test-runs
//	@Accept         json
//	@Produce        json
//	@Param          resultID    path        string  true    "Test Run Result ID"
//	@Success        200         {array} schema.AttachmentResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/test-runs/{resultID}/attachments [get]
func ListAttachments(testRunService services.TestRunService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		resultID := c.Params("resultID", "")
		if resultID == "" {
			return problemdetail.BadRequest(c, "missing resultID")
		}

		attachments, err := testRunService.GetAttachments(c.Context(), resultID)
		if err != nil {
			logger.Error(loggedmodule.ApiTestRuns, "failed to list attachments", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to list attachments")
		}

		return c.JSON(attachments)
	}
}
