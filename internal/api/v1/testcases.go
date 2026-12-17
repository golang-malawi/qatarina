// Handlers for TestCases endpoints
package v1

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/config"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/runnerclient"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/internal/validation"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
	"github.com/google/uuid"
)

// ListTestCases godoc
//
//	@ID				ListTestCases
//	@Summary		List Test Cases
//	@Description	List Test Cases
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			page		query		int		false	"Page number (1-based)"
//	@Param			pageSize	query		int		false	"Page size"
//	@Param			sortBy		query		string	false	"Sort field (created_at, updated_at, code, title, kind, is_draft, priority)"
//	@Param			sortOrder	query		string	false	"Sort order (asc, desc)"
//	@Param			search		query		string	false	"Search query (matches code, title, description, feature_or_module)"
//	@Param			kind		query		string	false	"Filter by kind"
//	@Param			isDraft		query		bool	false	"Filter by draft state"
//	@Param			priority	query		string	false	"Filter by priority (low, medium, high, urgent)"
//	@Success		200	{object}	schema.TestCaseListResponse
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases [get]
func ListTestCases(testCasesService services.TestCaseService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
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
		priority := strings.ToLower(strings.TrimSpace(c.Query("priority", "")))
		if priority != "" && priority != string(schema.ParsePriorityLevel(priority)) {
			return problemdetail.BadRequest(c, "invalid priority parameter, expected one of low, medium, high, urgent")
		}
		isDraftParam := strings.TrimSpace(c.Query("isDraft", ""))
		var isDraft *bool
		if isDraftParam != "" {
			val, err := strconv.ParseBool(isDraftParam)
			if err != nil {
				return problemdetail.BadRequest(c, "invalid isDraft parameter")
			}
			isDraft = &val
		}
		filter, err := visibleProjects(c, accessService)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch test cases")
		}
		suggested := false
		testCases, total, err := testCasesService.FindAllPaged(context.Background(), services.TestCaseQueryParams{
			Page:      page,
			PageSize:  pageSize,
			SortBy:    sortBy,
			SortOrder: sortOrder,
			Search:    search,
			Kind:      kind,
			IsDraft:   isDraft,
			Suggested: &suggested,
			Priority:  priority,
			Projects:  &filter,
		})
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch test cases")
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

// SearchTestCases godoc
//
//	@ID				SearchTestCases
//	@Summary		Search for Test Cases
//	@Description	Search for Test Cases
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	schema.TestCaseListResponse
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/query [get]
func SearchTestCases(testCaseService services.TestCaseService, accessService services.AccessService) fiber.Handler {
	return func(q *fiber.Ctx) error {
		keyword := q.Query("keyword", "")
		if keyword == "" {
			return problemdetail.BadRequest(q, "missing keyword parameter")
		}

		testCases, err := testCaseService.Search(q.Context(), keyword)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return q.JSON([]dbsqlc.TestCase{})
			}
		}
		filter, err := visibleProjects(q, accessService)
		if err != nil {
			return problemdetail.ServerErrorProblem(q, "failed to search test cases")
		}
		return q.JSON(onlyVisible(testCases, filter, func(tc dbsqlc.TestCase) int64 { return int64(tc.ProjectID.Int32) }))
	}
}

// GetOneTestCase godoc
//
//	@ID				GetOneTestCase
//	@Summary		Get a single Test Case
//	@Description	Get a single Test Case
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			testCaseID	path		string	true	"Test Case ID"
//	@Success		200			{object}	schema.TestCaseResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/{testCaseID} [get]
func GetOneTestCase(testCaseService services.TestCaseService) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testCaseID := c.Params("testCaseId", "")
		testCase, err := testCaseService.FindByID(context.Background(), testCaseID)
		if err != nil {
			return problemdetail.ServerErrorProblem(c, "failed to fetch test case with given id")
		}
		return c.JSON(schema.NewTestCaseResponse(testCase))
	}
}

// CreateTestCase godoc
//
//	@ID				CreateTestCase
//	@Summary		Create a new Test Case
//	@Description	Create a new Test Case
//	@Tags			test-cases
//	@Accept			json,multipart/form-data
//	@Produce		json
//	@Param			request	body		schema.CreateTestCaseRequest	true	"Create Test Case data"
//	@Param			script_file	formData	file	false	"Script file"
//	@Success		200		{object}	schema.TestCaseResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases [post]
func CreateTestCase(testCaseService services.TestCaseService, projectService services.ProjectService, logger logging.Logger, cfg *config.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.CreateTestCaseRequest)

		userID := authutil.GetAuthUserID(c)
		request.CreatedByID = strconv.Itoa(int(userID))

		fileHeader, err := c.FormFile("script_file")
		hasFile := err == nil && fileHeader != nil

		if hasFile {
			form, err := c.MultipartForm()
			if err != nil {
				logger.Error(loggedmodule.ApiTestCases, "failed to parse multipart form", "error", err)
				return problemdetail.BadRequest(c, "failed to parse multipart form")
			}

			if vals, ok := form.Value["project_id"]; ok && len(vals) > 0 {
				if pid, err := strconv.ParseInt(vals[0], 10, 64); err == nil {
					request.ProjectID = pid
				}
			}
			// … populate other fields …

			// ✅ Guard: block scripts if project setting disabled
			project, _ := projectService.FindByID(c.Context(), request.ProjectID)
			if !project.AutomatedTestingEnabled {
				return problemdetail.BadRequest(c, "Automated testing is disabled for this project")
			}

			// continue with saving file…
			saveDir := filepath.Join(cfg.Storage.LocalPath, "scripts")
			if err := os.MkdirAll(saveDir, os.ModePerm); err != nil {
				return problemdetail.ServerErrorProblem(c, "failed to create save directory")
			}
			savePath := filepath.Join(saveDir, fileHeader.Filename)
			normalizedRelative := filepath.ToSlash(filepath.Join("scripts", fileHeader.Filename))
			request.ScriptPath = normalizedRelative

			if err := c.SaveFile(fileHeader, savePath); err != nil {
				return problemdetail.ServerErrorProblem(c, "failed to save uploaded file")
			}

			if errors := validation.ValidateStruct(request); errors != nil {
				return problemdetail.ValidationErrors(c, "invalid data in request", errors)
			}
		} else {
			if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
				if validationErrors {
					return problemdetail.ValidationErrors(c, "invalid data in request", err)
				}
				return problemdetail.BadRequest(c, "failed to parse data in request")
			}
		}

		testCase, err := testCaseService.Create(context.Background(), request)
		if err != nil {
			return problemdetail.ServerErrorProblem(c, "failed to create a test case")
		}

		return c.JSON(schema.NewTestCaseResponseFromRow(testCase))
	}
}

// ExecuteTestCase godoc
//
//	@ID				ExecuteTestCase
//	@Summary		Execute a Test Case and create a Test Run
//	@Description	Execute a test case by running its script against the configured runner
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			test_case_id	path		string						true	"Test Case ID"
//	@Param			request			body		schema.ExecuteTestCaseRequest	true	"Execution request data"
//	@Success		202		{object}	schema.TestRunResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/{test_case_id}/execute [post]
func ExecuteTestCase(testCaseService services.TestCaseService, testRunService services.TestRunService, logger logging.Logger, cfg *config.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		caseID := c.Params("test_case_id")
		userID := authutil.GetAuthUserID(c)

		testCase, err := testCaseService.FindByID(c.Context(), caseID)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch test case", "error", err)
			return problemdetail.NotFound(c, "test case not found")
		}

		request := new(schema.ExecuteTestCaseRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error(loggedmodule.ApiTestCases, "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		if err := testRunService.CheckTestCaseExecutionEligibility(c.Context(), testCase.ID.String(), request.TestPlanID); err != nil {
			if errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(c, err.Error())
			}
			if errors.Is(err, services.ErrTestCaseClosed) {
				return problemdetail.Conflict(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestCases, "failed to check test case execution eligibility", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to check test case eligibility")
		}

		// Resolve relative script path to absolute path
		var resolvedScriptPath string
		if testCase.ScriptPath.Valid && testCase.ScriptPath.String != "" {
			resolvedScriptPath = filepath.Join(cfg.Storage.LocalPath, testCase.ScriptPath.String)
		} else {
			resolvedScriptPath = "" // fallback if no script path
		}

		testRunReq := &schema.TestRunRequest{
			ProjectID:    testCase.ProjectID.Int32,
			TestPlanID:   request.TestPlanID,
			TestCaseID:   caseID,
			OwnerID:      int32(userID),
			TestedByID:   int32(userID),
			AssignedToID: int32(userID),
			Code:         testCase.Code,
			Runner:       testCase.Runner.String,
			ScriptPath:   resolvedScriptPath,
		}

		createdRun, err := testRunService.Create(c.Context(), testRunReq)
		if err != nil {
			if errors.Is(err, services.ErrTestPlanLocked) {
				return problemdetail.Conflict(c, err.Error())
			}
			if errors.Is(err, services.ErrModuleFrozen) || errors.Is(err, services.ErrTestCaseDraft) {
				return problemdetail.BadRequest(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestRuns, "failed to create test run", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to create test run")
		}

		// Get WebSocket URL for the runner based on test case runner type
		var wsURL string
		runner := testCase.Runner.String
		if runner == "" {
			runner = request.Runner
		}

		switch runner {
		case "basi":
			wsURL = cfg.Runner.BasiWSURL
		case "playwright":
			wsURL = cfg.Runner.PlaywrightWSURL
		case "cypress":
			wsURL = cfg.Runner.CypressWSURL
		case "browseruse":
			wsURL = cfg.Runner.BrowserUseWSURL
		default:
			logger.Error(loggedmodule.ApiTestCases, "invalid runner type", "runner", runner)
			return problemdetail.BadRequest(c, "invalid runner specified")
		}

		// Start execution asynchronously (non-blocking)
		go func() {
			err := runnerclient.StreamRunnerAndCommit(
				testRunService,
				createdRun.ID.String(),
				testRunReq,
				wsURL,
				userID,
			)
			if err != nil {
				logger.Error(loggedmodule.ApiTestRuns, "failed to stream runner during execution", "error", err, "testRunID", createdRun.ID)
			}
		}()

		// Return immediately with test run details (HTTP 202 Accepted)
		return c.Status(fiber.StatusAccepted).JSON(schema.NewTestRunResponseFromEntity(createdRun))
	}
}

// ValidateTestCaseScript godoc
//
//	@ID             ValidateTestCaseScript
//	@Summary        Validate a runner script without creating a test case
//	@Description    Validate a test script by sending it to the configured runner before creation
//	@Tags           test-cases
//	@Accept         multipart/form-data
//	@Produce        json
//	@Param          script_file formData file true "Script file"
//	@Param          runner      formData string true "Runner"
//	@Success        200 {object} map[string]interface{}
//	@Failure        400 {object} problemdetail.ProblemDetail
//	@Failure        500 {object} problemdetail.ProblemDetail
//	@Router         /v1/test-cases/validate-script [post]
func ValidateTestCaseScript(logger logging.Logger, cfg *config.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		fileHeader, err := c.FormFile("script_file")
		if err != nil || fileHeader == nil {
			return problemdetail.BadRequest(c, "script file is required")
		}

		runner := c.FormValue("runner")
		if runner == "" {
			return problemdetail.BadRequest(c, "runner is required")
		}

		file, err := fileHeader.Open()
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to open script file", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to read script file")
		}
		defer file.Close()

		output, state, status, err := postScriptToRunner(file, fileHeader.Filename, runner, cfg)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to validate script", "error", err)
			return problemdetail.BadRequest(c, fmt.Sprintf("script validation failed: %v", err))
		}

		if status != http.StatusOK || state == dbsqlc.TestRunStateFailed {
			return problemdetail.BadRequest(c, fmt.Sprintf("script validation failed: %s", output))
		}

		// Build relative path for consistency
		normalizedRelative := filepath.ToSlash(filepath.Join("scripts", fileHeader.Filename))

		return c.JSON(fiber.Map{
			"valid":       true,
			"output":      output,
			"state":       string(state),
			"script_path": normalizedRelative,
		})
	}
}

func postScriptToRunner(file multipart.File, filename, runner string, cfg *config.Config) (string, dbsqlc.TestRunState, int, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	formFile, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", dbsqlc.TestRunStateFailed, 0, err
	}

	if _, err := io.Copy(formFile, file); err != nil {
		return "", dbsqlc.TestRunStateFailed, 0, err
	}

	writer.WriteField("runner", runner)
	if err := writer.Close(); err != nil {
		return "", dbsqlc.TestRunStateFailed, 0, err
	}

	var runnerURL string
	switch runner {
	case "basi":
		runnerURL = cfg.Runner.BasiURL
	case "playwright":
		runnerURL = cfg.Runner.PlaywrightURL
	case "cypress":
		runnerURL = cfg.Runner.CypressURL
	case "browseruse":
		runnerURL = cfg.Runner.BrowserUseURL
	default:
		return "", dbsqlc.TestRunStateFailed, 0, fmt.Errorf("invalid runner specified")
	}

	resp, err := http.Post(runnerURL, writer.FormDataContentType(), &buf)
	if err != nil {
		return "", dbsqlc.TestRunStateFailed, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var output string
	var msgs []schema.RunnerMessage
	if err := json.Unmarshal(body, &msgs); err != nil {
		output = string(body)
	} else {
		var logs []string
		for _, m := range msgs {
			logs = append(logs, fmt.Sprintf("[%s] %s", m.Type, m.Content))
		}
		output = strings.Join(logs, "\n")
	}

	return output, determineStateFromRunnerOutput(output), resp.StatusCode, nil
}

// BulkCreateTestCases godoc
//
//	@ID				BulkCreateTestCases
//	@Summary		Create multiple Test Cases at once
//	@Description	Create multiple Test Cases at once
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.BulkCreateTestCases	true	"Bulk Create Test Case data"
//	@Success		200		{object}	schema.TestCaseListResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/bulk [post]
func BulkCreateTestCases(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.BulkCreateTestCases)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error(loggedmodule.ApiTestCases, "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		createdByID := strconv.Itoa(int(authutil.GetAuthUserID(c)))
		for i := range request.TestCases {
			request.TestCases[i].CreatedByID = createdByID
		}

		testCases, _, err := testCaseService.BulkCreate(context.Background(), request)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to create test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to create test cases")
		}

		return c.JSON(schema.TestCaseListResponse{
			TestCases: schema.NewTestCaseResponseList(testCases),
		})
	}
}

// UpdateTestCase godoc
//
//	@ID             UpdateTestCase
//	@Summary        Update a Test Case
//	@Description    Update a Test Case
//	@Tags           test-cases
//	@Accept         json,multipart/form-data
//	@Produce        json
//	@Param          testCaseID  path        string      true    "Test Case ID"
//	@Param          request     body        schema.UpdateTestCaseRequest    true    "Test Case update data"
//	@Param          script_file formData    file    false   "Script file"
//	@Success        200         {object}    schema.TestCaseResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/test-cases/{testCaseID} [post]
func UpdateTestCase(testCaseService services.TestCaseService, projectService services.ProjectService, logger logging.Logger, cfg *config.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.UpdateTestCaseRequest)
		fileHeader, err := c.FormFile("script_file")
		hasFile := err == nil && fileHeader != nil

		if hasFile {
			form, err := c.MultipartForm()
			if err != nil {
				return problemdetail.BadRequest(c, "failed to parse multipart form")
			}

			if vals, ok := form.Value["id"]; ok && len(vals) > 0 {
				request.ID = vals[0]
			}
			if vals, ok := form.Value["project_id"]; ok && len(vals) > 0 {
				if pid, err := strconv.ParseInt(vals[0], 10, 64); err == nil {
					request.ProjectID = pid
				}
			}
			// … populate other fields …

			// ✅ Guard: block scripts if project setting disabled
			project, _ := projectService.FindByID(c.Context(), request.ProjectID)
			if !project.AutomatedTestingEnabled {
				return problemdetail.BadRequest(c, "Automated testing is disabled for this project")
			}

			saveDir := filepath.Join(cfg.Storage.LocalPath, "scripts")
			if err := os.MkdirAll(saveDir, os.ModePerm); err != nil {
				return problemdetail.ServerErrorProblem(c, "failed to create save directory")
			}
			savePath := filepath.Join(saveDir, fileHeader.Filename)
			normalizedRelative := filepath.ToSlash(filepath.Join("scripts", fileHeader.Filename))
			request.ScriptPath = normalizedRelative

			if err := c.SaveFile(fileHeader, savePath); err != nil {
				return problemdetail.ServerErrorProblem(c, "failed to save uploaded file")
			}
		} else {
			if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
				if validationErrors {
					return problemdetail.ValidationErrors(c, "invalid data in request", err)
				}
				return problemdetail.BadRequest(c, "failed to parse data in request")
			}
		}

		updated, err := testCaseService.Update(context.Background(), request)
		if err != nil {
			return problemdetail.ServerErrorProblem(c, "failed to update test case")
		}

		return c.JSON(schema.NewTestCaseResponseFromRow(updated))
	}
}

// DeleteTestCase godoc
//
//	@ID				DeleteTestCase
//	@Summary		Delete a test case
//	@Description	Delete a test case
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			testCaseID	path		string	true	"Test Case ID"
//	@Success		200			{object}	map[string]string	"Success message"
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/{testCaseID} [delete]
func DeleteTestCase(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testCaseIDParam := c.Params("testCaseID")

		err := testCaseService.DeleteByID(c.Context(), testCaseIDParam)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Error("test case not found", "error", err)
				return problemdetail.ServerErrorProblem(c, "no test case to delete")
			}
			logger.Error("failed to delete test case", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to delete case")
		}

		return c.JSON(fiber.Map{
			"message": "Test case deleted successfully",
		})
	}
}

// MarkTestCaseAsDraft godoc
//
//	@ID				MarkTestCaseAsDraft
//	@Summary		Mark a test case as draft
//	@Description	Mark a test case as draft
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			testCaseID	path		string	true	"Test Case ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/{testCaseID}/mark-draft [post]
func MarkTestCaseAsDraft(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testCaseID := c.Params("testCaseID", "")
		if testCaseID == "" {
			return problemdetail.BadRequest(c, "missing testCaseID")
		}
		_, err := uuid.Parse(testCaseID)
		if err != nil {
			return problemdetail.BadRequest(c, "invalid testCaseID")
		}

		err = testCaseService.MarkAsDraft(c.Context(), testCaseID)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to mark test case as draft ", slog.String("testCaseID", testCaseID), "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to mark test case as draft")
		}

		return c.JSON(fiber.Map{
			"message": "Test case marked as draft",
		})
	}
}

// UnMarkTestCaseAsDraft godoc
//
//	@ID				UnMarkTestCaseAsDraft
//	@Summary		Mark a test case as draft
//	@Description	Mark a test case as draft
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			testCaseID	path		string	true	"Test Case ID"
//	@Success		200			{object}	interface{}
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/{testCaseID}/unmark-draft [post]
func UnMarkTestCaseAsDraft(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testCaseID := c.Params("testCaseID", "")
		if testCaseID == "" {
			return problemdetail.BadRequest(c, "missing testCaseID")
		}
		_, err := uuid.Parse(testCaseID)
		if err != nil {
			return problemdetail.BadRequest(c, "invalid testCaseID")
		}
		err = testCaseService.UnMarkAsDraft(c.Context(), testCaseID)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to unmark test case as draft", slog.String("testCaseID", testCaseID), "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to unmark test case as draft")
		}

		return c.JSON(fiber.Map{
			"message": "Test case unmarked as draft",
		})
	}
}

// GetExecutionSummary godoc
//
//	@ID				GetExecutionSummary
//	@Summary		Get execution summary for assigned test cases
//	@Description	Get execution summary for assigned test cases
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Success		200			{array}	schema.TestCaseExecutionSummary
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/me/test-cases/summary [get]
func GetExecutionSummary(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userID := authutil.GetAuthUserID(c)

		summaries, err := testCasesService.GetExecutionSummaryByUser(c.Context(), userID)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch execution summary", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch execution summary")
		}

		return c.JSON(summaries)
	}
}

// ListClosedTestCases godoc
//
//	@ID				ListClosedTestCases
//	@Summary		List Completed/Closed Test Cases
//	@Description	List Completed/Closed Test Cases
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	schema.TestCaseListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-cases/closed [get]
func ListClosedTestCases(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID")
		if err != nil || projectID == 0 {
			return problemdetail.BadRequest(c, "missing projectID")
		}

		testCases, err := testCasesService.FindAllClosed(c.Context(), int64(projectID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch closed test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch closed test cases")
		}

		return c.JSON(schema.TestCaseListResponse{TestCases: testCases})
	}
}

// ListFailingTestCases godoc
//
//	@ID				ListFailingTestCases
//	@Summary		List Failing Test Cases
//	@Description	List Failing Test Cases
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	schema.TestCaseListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-cases/failing [get]
func ListFailingTestCases(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID")
		if err != nil || projectID == 0 {
			return problemdetail.BadRequest(c, "missing projectID")
		}

		testCases, err := testCasesService.FindAllFailing(c.Context(), int64(projectID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch feailing test cases")
			return problemdetail.ServerErrorProblem(c, "failed to fetch failing test cases")
		}

		return c.JSON(schema.TestCaseListResponse{TestCases: testCases})
	}
}

// ListScheduledTestCases godoc
//
// @ID          ListScheduledTestCases
// @Summary     List Scheduled Test Cases
// @Description List all test cases scheduled for execution
// @Tags        test-cases
// @Accept      json
// @Produce     json
// @Param       projectID path string true "Project ID"
// @Success     200 {object} schema.TestCaseListResponse
// @Failure     400 {object} problemdetail.ProblemDetail
// @Failure     500 {object} problemdetail.ProblemDetail
// @Router      /v1/projects/{projectID}/test-cases/scheduled [get]
func ListScheduledTestCases(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID")
		if err != nil || projectID == 0 {
			return problemdetail.BadRequest(c, "missing projectID")
		}

		testCases, err := testCasesService.FindAllScheduled(c.Context(), int64(projectID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch scheduled test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch scheduled test cases")
		}

		return c.JSON(schema.TestCaseListResponse{TestCases: testCases})
	}
}

// ListBlockedTestCases godoc
//
//	@ID				ListBlockedTestCases
//	@Summary		List all test cases that are currently blocked
//	@Description	List all test cases that are currently blocked
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	schema.TestCaseListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-cases/blocked [get]
func ListBlockedTestCases(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID")
		if err != nil || projectID == 0 {
			return problemdetail.BadRequest(c, "missing projectID")
		}

		testCases, err := testCasesService.FindAllBlocked(c.Context(), int64(projectID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch blocked test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch blocked test cases")
		}

		return c.JSON(schema.TestCaseListResponse{TestCases: testCases})
	}
}

// SuggestTestCase godoc
//
//	@ID				SuggestTestCase
//	@Summary		Suggest a new Test Case
//	@Description	Suggest a new Test Case
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.CreateSuggestedTestCaseRequest 	true	"Suggest Test Case data"
//	@Success		200			{object}	schema.TestCaseResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/suggest [post]
func SuggestTestCase(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		req := new(schema.CreateSuggestedTestCaseRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, req); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in the request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		userID := authutil.GetAuthUserID(c)
		req.CreatedByID = userID

		tc, err := testCaseService.Suggest(c.Context(), req)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to suggest test case", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to suggest test case")
		}

		return c.JSON(schema.NewTestCaseResponseFromRow(tc))
	}
}

// ListSuggestedTestCases godoc
//
//	@ID				ListSuggestedTestCases
//	@Summary		List suggested test cases for a project
//	@Description	List suggested test cases for a project
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path 		string	true	"Project ID"
//	@Success		200			{object}	schema.TestCaseListResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/test-cases/suggested [get]
func ListSuggestedTestCases(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID")
		if err != nil || projectID == 0 {
			return problemdetail.BadRequest(c, "missing or invalid project ID")
		}

		testCases, err := testCaseService.FindAllSuggested(c.Context(), int64(projectID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch suggested test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch suggested test cases")
		}

		return c.JSON(schema.TestCaseListResponse{TestCases: schema.NewTestCaseResponseList(testCases)})
	}
}

// AcceptSuggestedTestCase godoc
//
//	@ID				AcceptSuggestedTestCase
//	@Summary		Accept a suggested test case
//	@Description	Accept a suggested test case
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			testCaseID	path		string	true	"Test Case ID"
//	@Success		200			{object}	map[string]string
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/{testCaseID}/accept [post]
func AcceptSuggestedTestCase(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Params("testCaseID", "")
		if id == "" {
			return problemdetail.BadRequest(c, "missing testCaseID")
		}

		if err := testCaseService.AcceptSuggested(c.Context(), id); err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to accept suggested test case", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to accept suggested test case")
		}

		return c.JSON(fiber.Map{
			"message": "Suggested test case accepted",
		})
	}
}

// RejectSuggestedTestCase godoc
//
//	@ID				RejectSuggestedTestCase
//	@Summary		Reject a suggested Test Case
//	@Description	Reject a suggested Test Case
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			testCaseID	path		string	true	"Test Case ID"
//	@Success		200			{object}	map[string]string
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/{testCaseID}/reject [delete]
func RejectSuggestedTestCase(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Params("testCaseID", "")
		if id == "" {
			return problemdetail.BadRequest(c, "missing testCaseID")
		}

		if err := testCaseService.RejectSuggested(c.Context(), id); err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to reject suggested test case", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to reject suggested test case")
		}

		return c.JSON(fiber.Map{
			"message": "Suggested test case rejected",
		})
	}
}

// determineStateFromRunnerOutput inspects the runner output and decides pass/fail
func determineStateFromRunnerOutput(output string) dbsqlc.TestRunState {
	lower := strings.ToLower(output)

	// treat common success phrases
	if strings.Contains(lower, "pass") ||
		strings.Contains(lower, "success") ||
		strings.Contains(lower, "all tests passed") {
		return dbsqlc.TestRunStatePassed
	}

	// treat common failure/error phrases
	if strings.Contains(lower, "fail") ||
		strings.Contains(lower, "error") ||
		strings.Contains(lower, "stderr") ||
		strings.Contains(lower, "assertion failed") ||
		strings.Contains(lower, "exception") {
		return dbsqlc.TestRunStateFailed
	}

	// fallback if nothing matched
	return dbsqlc.TestRunStatePending
}

// GetScriptTestPlanTestCases godoc
//
// @ID          GetScriptTestPlanTestCases
// @Summary     List all script-based test cases of a test plan
// @Description Returns only test cases that have a runner and script_path set
// @Tags        test-cases, test-plans
// @Accept      json
// @Produce     json
// @Param       testPlanID path int true "Test Plan ID"
// @Success     200 {object} schema.TestCaseListResponse
// @Failure     400 {object} problemdetail.ProblemDetail
// @Failure     500 {object} problemdetail.ProblemDetail
// @Router      /v1/test-plans/{testPlanID}/script-test-cases [get]
func GetScriptTestPlanTestCases(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testPlanID, err := c.ParamsInt("testPlanID", 0)
		if err != nil || testPlanID == 0 {
			return problemdetail.BadRequest(c, "invalid testPlanID in request")
		}

		testCases, err := testCaseService.FindScriptCasesByPlanID(c.Context(), int64(testPlanID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Info(loggedmodule.ApiTestPlans, "no script test cases found", "error", err)
				return c.JSON(schema.TestCaseListResponse{})
			}
			logger.Error(loggedmodule.ApiTestPlans, "failed to fetch script test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch script test cases")
		}

		return c.JSON(schema.TestCaseListResponse{
			TestCases: schema.NewTestCaseResponseList(testCases),
		})
	}
}

// BranchTestCase godoc
//
//	@ID             BranchTestCase
//	@Summary        Branch a Test Case
//	@Description    Create a new test case by branching from an existing one.
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          testCaseID  path        string  true    "Parent Test Case ID"
//	@Success        200 {object}    schema.TestCaseResponse
//	@Failure        400 {object}    problemdetail.ProblemDetail
//	@Failure        404 {object}    problemdetail.ProblemDetail
//	@Failure        500 {object}    problemdetail.ProblemDetail
//	@Router         /v1/test-cases/{testCaseID}/branch [post]
func BranchTestCase(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		parentID := c.Params("testCaseID")
		parent, err := testCaseService.FindByID(c.Context(), parentID)
		if err != nil {
			return problemdetail.NotFound(c, "parent test case not found")
		}

		req := &schema.CreateTestCaseRequest{
			ProjectID:        int64(parent.ProjectID.Int32),
			Kind:             string(parent.Kind),
			FeatureOrModule:  parent.FeatureOrModule.String,
			Title:            parent.Title + " (branch)",
			Description:      parent.Description,
			Preconditions:    parent.Preconditions.String,
			Tags:             parent.Tags,
			IsDraft:          true,
			Runner:           parent.Runner.String,
			ScriptPath:       parent.ScriptPath.String,
			ParentTestCaseID: parentID,
			CreatedByID:      strconv.Itoa(int(authutil.GetAuthUserID(c))),
		}

		branched, err := testCaseService.Create(c.Context(), req)
		if err != nil {
			return problemdetail.ServerErrorProblem(c, "failed to branch test case")
		}

		return c.JSON(schema.NewTestCaseResponseFromRow(branched))
	}
}

// TransferTestCase godoc
//
//	@ID             TransferTestCase
//	@Summary        Transfer a Test Case to another project
//	@Description    Transfer an existing test case to a different project ID and feature/module
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          testCaseID  path        string                      true    "Test Case ID"
//	@Param          request     body        schema.TransferTestCaseRequest true    "Transfer request data"
//	@Success        200         {object}    schema.TestCaseResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/test-cases/{testCaseID}/transfer [post]
func TransferTestCase(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		testCaseID := c.Params("testCaseID")
		if testCaseID == "" {
			return problemdetail.BadRequest(c, "missing testCaseID")
		}

		request := new(schema.TransferTestCaseRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		// Pass the whole request struct so it includes FeatureOrModule
		updated, err := testCaseService.Transfer(c.Context(), testCaseID, *request)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to transfer test case", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to transfer test case")
		}

		return c.JSON(schema.NewTestCaseResponseFromRow(updated))
	}
}

// BulkDeleteTestCases godoc
//
//	@ID				BulkDeleteTestCases
//	@Summary		Delete the selected test cases of a project
//	@Description	Delete the test cases ticked in a project's test case list, or with select_all every test case matching the search except the excluded ones
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.BulkDeleteTestCasesRequest	true	"Test cases to delete"
//	@Success		200		{object}	schema.BulkDeleteTestCasesResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/bulk-delete [post]
func BulkDeleteTestCases(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.BulkDeleteTestCasesRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}
		if request.Selection.IsEmpty() {
			return problemdetail.BadRequest(c, services.ErrEmptyTestCaseSelection.Error())
		}

		deleted, err := testCaseService.DeleteBySelection(c.Context(), request.Selection)
		if err != nil {
			if errors.Is(err, services.ErrSelectionHasUnselectedBranches) {
				return problemdetail.Conflict(c, err.Error())
			}
			logger.Error(loggedmodule.ApiTestCases, "failed to delete test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to delete test cases")
		}

		return c.JSON(schema.BulkDeleteTestCasesResponse{Deleted: deleted})
	}
}

// maxListedSelectionDrafts caps how many draft codes are returned for display
const maxListedSelectionDrafts = 10

// ListSelectionDrafts godoc
//
//	@ID				ListSelectionDrafts
//	@Summary		List the drafts among the selected test cases of a project
//	@Description	List the drafts among the test cases ticked in a project's test case list, or with select_all every test case matching the search except the excluded ones. Drafts cannot be assigned to testers, so they are skipped when the selection is used in a test plan.
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.SelectionDraftsRequest	true	"Selected test cases"
//	@Success		200		{object}	schema.SelectionDraftsResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/selection-drafts [post]
func ListSelectionDrafts(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.SelectionDraftsRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}
		if request.Selection.IsEmpty() {
			return problemdetail.BadRequest(c, services.ErrEmptyTestCaseSelection.Error())
		}

		drafts, err := testCaseService.FindDraftsBySelection(c.Context(), request.Selection)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to find drafts in selection", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to find drafts in selection")
		}

		response := schema.SelectionDraftsResponse{
			Count:       len(drafts),
			TestCaseIDs: make([]string, 0, len(drafts)),
			Codes:       make([]string, 0, min(len(drafts), maxListedSelectionDrafts)),
		}
		for i, d := range drafts {
			response.TestCaseIDs = append(response.TestCaseIDs, d.ID.String())
			if i < maxListedSelectionDrafts {
				response.Codes = append(response.Codes, d.Code)
			}
		}
		return c.JSON(response)
	}
}

// BulkTransferTestCases godoc
//
//	@ID				BulkTransferTestCases
//	@Summary		Transfer the selected test cases of a project to another project
//	@Description	Move the test cases ticked in a project's test case list, or with select_all every test case matching the search except the excluded ones, to another project and feature/module
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.BulkTransferTestCasesRequest	true	"Test cases to transfer and where to"
//	@Success		200		{object}	schema.BulkTransferTestCasesResponse
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/test-cases/bulk-transfer [post]
func BulkTransferTestCases(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.BulkTransferTestCasesRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}
		if request.Selection.IsEmpty() {
			return problemdetail.BadRequest(c, services.ErrEmptyTestCaseSelection.Error())
		}

		transferred, err := testCaseService.TransferBySelection(c.Context(), *request)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return problemdetail.BadRequest(c, "target project not found")
			}
			logger.Error(loggedmodule.ApiTestCases, "failed to transfer test cases", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to transfer test cases")
		}

		return c.JSON(schema.BulkTransferTestCasesResponse{Transferred: transferred})
	}
}

// GetProjectTestCasesSummary godoc
//
//	@ID				GetProjectTestCaseSummary
//	@Summary		Get summary of test cases for a project
//	@Description	Get summary of test cases for a project
//	@Tags			test-cases
//	@Accept			json
//	@Produce		json
//	@Param			projectID	path		string	true	"Project ID"
//	@Success		200			{object}	schema.ProjectTestCaseSummaryResponse
//	@Failure		400			{object}	problemdetail.ProblemDetail
//	@Failure		500			{object}	problemdetail.ProblemDetail
//	@Router			/v1/projects/{projectID}/summary [get]
func GetProjectTestCasesSummary(testCaseService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		projectID, err := c.ParamsInt("projectID")
		if err != nil || projectID == 0 {
			return problemdetail.BadRequest(c, "missing or invalid project ID")
		}

		summary, err := testCaseService.GetSummary(c.Context(), int64(projectID))
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch project test case summary", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to fetch project test case summary")
		}

		return c.JSON(summary)
	}
}
