package v1

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
	"github.com/google/uuid"
)

// parseInboxFilters reads the inbox filter query parameters shared by the inbox list
// and Previous/Next navigation, so both follow the same list
func parseInboxFilters(ctx *fiber.Ctx) *schema.InboxFilterParams {
	var projects []int32
	if raw := ctx.Query("projects", ""); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if p = strings.TrimSpace(p); p != "" {
				if projectID, err := strconv.Atoi(p); err == nil {
					projects = append(projects, int32(projectID))
				}
			}
		}
	}

	return &schema.InboxFilterParams{
		UserID:        authutil.GetAuthUserID(ctx),
		IncludeClosed: ctx.QueryBool("includeClosed", false),
		NotRunOnly:    ctx.QueryBool("notRunOnly", false),
		Projects:      projects,
		EnvironmentID: int32(ctx.QueryInt("environmentID", 0)),
		TestPlanID:    int64(ctx.QueryInt("testPlanFilter", 0)),
		Module:        strings.TrimSpace(ctx.Query("module", "")),
		Search:        strings.TrimSpace(ctx.Query("search", "")),
		UnreadOnly:    ctx.QueryBool("unreadOnly", false),
	}
}

// limitInboxToVisible narrows the inbox to the projects the user can still
// see, so assignments in a private project they have left stay hidden. It
// returns false when no project is left, in which case the inbox is empty:
// the services treat an empty project list as every project.
func limitInboxToVisible(ctx *fiber.Ctx, accessService services.AccessService, params *schema.InboxFilterParams) (bool, error) {
	filter, err := visibleProjects(ctx, accessService)
	if err != nil {
		return false, err
	}
	if filter.All {
		return true, nil
	}
	if len(params.Projects) == 0 {
		params.Projects = filter.IDList()
	} else {
		kept := make([]int32, 0, len(params.Projects))
		for _, id := range params.Projects {
			if filter.Allows(int64(id)) {
				kept = append(kept, id)
			}
		}
		params.Projects = kept
	}
	return len(params.Projects) > 0, nil
}

// ListAssignedTestCases godoc
//
//	@ID             ListAssignedTestCases
//	@Summary        List Test Cases assigned to the current user
//	@Description    List Test Cases assigned to the current user
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          page        query       int     false   "Page number (1-based)"
//	@Param          pageSize    query       int     false   "Page size"
//	@Param          includeClosed   query   bool    false   "Include closed test cases and test cases of closed test plans"
//	@Param          notRunOnly       query   bool    false   "Only include test cases with no runs in their test plan"
//	@Param          projects        query   string  false   "Comma-separated project IDs to filter by"
//	@Param          environmentID   query   int     false   "Environment ID to filter by"
//	@Param          testPlanFilter  query   int     false   "Test Plan ID to filter by"
//	@Param          module          query   string  false   "Feature or module name to filter by"
//	@Param          search          query   string  false   "Search title, code or feature/module"
//	@Param          unreadOnly      query   bool    false   "Only include test cases that have not been viewed"
//	@Success        200         {object}    schema.AssignedTestCaseListResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/me/test-cases/inbox [get]
func ListAssignedTestCases(testCasesService services.TestCaseService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		page := ctx.QueryInt("page", 1)
		pageSize := ctx.QueryInt("pageSize", 20)

		params := parseInboxFilters(ctx)
		params.PageSize = pageSize
		params.Page = (page - 1) * pageSize

		visible, err := limitInboxToVisible(ctx, accessService, params)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to fetch assigned test cases")
		}
		if !visible {
			return ctx.JSON(schema.AssignedTestCaseListResponse{
				TestCases:  []schema.AssignedTestCase{},
				Pagination: &schema.Pagination{Page: page, PageSize: pageSize},
			})
		}

		testCases, totalCount, err := testCasesService.FindAllAssignedToUser(ctx.Context(), params)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch assigned test cases", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to fetch assigned test cases")
		}

		return ctx.JSON(schema.AssignedTestCaseListResponse{
			TestCases: testCases,
			Pagination: &schema.Pagination{
				Page:     page,
				PageSize: pageSize,
				Total:    totalCount,
			},
		})

	}
}

// GetInboxFilterOptions godoc
//
//	@ID             GetInboxFilterOptions
//	@Summary        List the filter options for the current user's inbox
//	@Description    List the distinct projects, environments, test plans and modules found in the current user's inbox. With projects set, environments, test plans and modules only come from those projects.
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          includeClosed   query   bool    false   "Include closed test cases"
//	@Param          projects        query   string  false   "Comma-separated project IDs to limit environments, test plans and modules to"
//	@Success        200         {object}    schema.InboxFilterOptionsResponse
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/me/test-cases/inbox/filter-options [get]
func GetInboxFilterOptions(testCasesService services.TestCaseService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		params := parseInboxFilters(ctx)
		filter, err := visibleProjects(ctx, accessService)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to fetch inbox filter options")
		}
		visible, err := limitInboxToVisible(ctx, accessService, params)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to fetch inbox filter options")
		}
		empty := schema.InboxFilterOptionsResponse{
			Projects:     []schema.InboxFilterOption{},
			Environments: []schema.InboxFilterOption{},
			TestPlans:    []schema.InboxFilterOption{},
			Modules:      []schema.InboxFilterOption{},
		}
		if !visible {
			return ctx.JSON(empty)
		}

		options, err := testCasesService.FindInboxFilterOptions(ctx.Context(), params.UserID, params.IncludeClosed, params.Projects)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch inbox filter options", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to fetch inbox filter options")
		}
		// The project choices come from the whole inbox, so drop the ones the
		// user can no longer see
		options.Projects = onlyVisible(options.Projects, filter, func(o schema.InboxFilterOption) int64 {
			id, _ := strconv.ParseInt(o.Value, 10, 64)
			return id
		})

		return ctx.JSON(options)
	}
}

// GetAssignedTestCase godoc
//
//	@ID             GetAssignedTestCase
//	@Summary        Get a single Test Case from the current user's inbox
//	@Description    Get a single Test Case assigned to the current user in a Test Plan, regardless of which inbox page it is on. Without testPlanID it picks the open assignment, or the latest one when every test plan it is in is closed.
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          testCaseID  path        string  true    "Test Case ID"
//	@Param          testPlanID  query       int     false   "Test Plan ID"
//	@Success        200         {object}    schema.AssignedTestCase
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        404         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/me/test-cases/inbox/{testCaseID} [get]
func GetAssignedTestCase(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		userID := authutil.GetAuthUserID(ctx)
		testCaseID := ctx.Params("testCaseID", "")
		if _, err := uuid.Parse(testCaseID); err != nil {
			return problemdetail.BadRequest(ctx, "invalid test case id")
		}

		testCase, err := testCasesService.FindAssignedToUserByID(ctx.Context(), userID, testCaseID, int64(ctx.QueryInt("testPlanID", 0)))
		if err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(ctx, "test case not found in inbox")
			}
			logger.Error(loggedmodule.ApiTestCases, "failed to fetch assigned test case", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to fetch assigned test case")
		}

		return ctx.JSON(testCase)
	}
}

// GetInboxNavigation godoc
//
//	@ID             GetInboxNavigation
//	@Summary        Get the previous and next Test Cases in the current user's inbox
//	@Description    Get the neighbouring inbox rows around a Test Case in a Test Plan, following the inbox order and the same filters as the inbox list, with its position. Empty IDs mean there is none in that direction.
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          testCaseID      path    string  true    "Test Case ID"
//	@Param          testPlanID      query   int     true    "Test Plan ID"
//	@Param          includeClosed   query   bool    false   "Include closed test cases and test cases of closed test plans"
//	@Param          notRunOnly       query   bool    false   "Only include test cases with no runs in their test plan"
//	@Param          projects        query   string  false   "Comma-separated project IDs to filter by"
//	@Param          environmentID   query   int     false   "Environment ID to filter by"
//	@Param          testPlanFilter  query   int     false   "Test Plan ID to filter by"
//	@Param          module          query   string  false   "Feature or module name to filter by"
//	@Param          search          query   string  false   "Search title, code or feature/module"
//	@Param          unreadOnly      query   bool    false   "Only include test cases that have not been viewed"
//	@Success        200         {object}    schema.InboxNavigationResponse
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        404         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/me/test-cases/inbox/{testCaseID}/navigation [get]
func GetInboxNavigation(testCasesService services.TestCaseService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		testCaseID := ctx.Params("testCaseID", "")
		if _, err := uuid.Parse(testCaseID); err != nil {
			return problemdetail.BadRequest(ctx, "invalid test case id")
		}

		testPlanID := ctx.QueryInt("testPlanID", 0)
		if testPlanID <= 0 {
			return problemdetail.BadRequest(ctx, "invalid test plan id")
		}

		params := parseInboxFilters(ctx)
		visible, err := limitInboxToVisible(ctx, accessService, params)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to find inbox navigation")
		}
		if !visible {
			return problemdetail.NotFound(ctx, "test case not found in inbox")
		}

		nav, err := testCasesService.FindInboxNavigation(ctx.Context(), params, testCaseID, int64(testPlanID))
		if err != nil {
			if errors.Is(err, services.ErrNotFound) {
				return problemdetail.NotFound(ctx, "test case not found in inbox")
			}
			logger.Error(loggedmodule.ApiTestCases, "failed to find inbox navigation", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to find inbox navigation")
		}

		return ctx.JSON(nav)
	}
}

// GetInboxUnseenCount godoc
//
//	@ID             GetInboxUnseenCount
//	@Summary        Count unseen Test Cases in the current user's inbox
//	@Description    Count open Test Cases assigned to the current user that they have not viewed yet
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Success        200         {object}    schema.InboxUnseenCountResponse
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/me/test-cases/inbox/unseen-count [get]
func GetInboxUnseenCount(testCasesService services.TestCaseService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		userID := authutil.GetAuthUserID(ctx)

		params := &schema.InboxFilterParams{}
		visible, err := limitInboxToVisible(ctx, accessService, params)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to count unseen test cases")
		}
		if !visible {
			return ctx.JSON(schema.InboxUnseenCountResponse{UnseenCount: 0})
		}

		count, err := testCasesService.CountUnseenAssignedToUser(ctx.Context(), userID, params.Projects)
		if err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to count unseen test cases", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to count unseen test cases")
		}

		return ctx.JSON(schema.InboxUnseenCountResponse{UnseenCount: count})
	}
}

// MarkInboxTestCaseViewed godoc
//
//	@ID             MarkInboxTestCaseViewed
//	@Summary        Mark a Test Case in the current user's inbox as viewed
//	@Description    Mark a Test Case in a Test Plan in the current user's inbox as viewed, or in every Test Plan without testPlanID
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          testCaseID  path        string  true    "Test Case ID"
//	@Param          testPlanID  query       int     false   "Test Plan ID"
//	@Success        204
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/me/test-cases/inbox/{testCaseID}/view [post]
func MarkInboxTestCaseViewed(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		userID := authutil.GetAuthUserID(ctx)
		testCaseID := ctx.Params("testCaseID", "")
		if _, err := uuid.Parse(testCaseID); err != nil {
			return problemdetail.BadRequest(ctx, "invalid test case id")
		}

		if err := testCasesService.MarkAssignedAsViewed(ctx.Context(), userID, testCaseID, int64(ctx.QueryInt("testPlanID", 0))); err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to mark test case as viewed", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to mark test case as viewed")
		}

		return ctx.SendStatus(fiber.StatusNoContent)
	}
}

// MarkInboxTestCaseUnread godoc
//
//	@ID             MarkInboxTestCaseUnread
//	@Summary        Mark a Test Case in the current user's inbox as unread
//	@Description    Mark a Test Case in a Test Plan in the current user's inbox as unread, or in every Test Plan without testPlanID
//	@Tags           test-cases
//	@Accept         json
//	@Produce        json
//	@Param          testCaseID  path        string  true    "Test Case ID"
//	@Param          testPlanID  query       int     false   "Test Plan ID"
//	@Success        204
//	@Failure        400         {object}    problemdetail.ProblemDetail
//	@Failure        500         {object}    problemdetail.ProblemDetail
//	@Router         /v1/me/test-cases/inbox/{testCaseID}/unread [post]
func MarkInboxTestCaseUnread(testCasesService services.TestCaseService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		userID := authutil.GetAuthUserID(ctx)
		testCaseID := ctx.Params("testCaseID", "")
		if _, err := uuid.Parse(testCaseID); err != nil {
			return problemdetail.BadRequest(ctx, "invalid test case id")
		}

		if err := testCasesService.MarkAssignedAsUnread(ctx.Context(), userID, testCaseID, int64(ctx.QueryInt("testPlanID", 0))); err != nil {
			logger.Error(loggedmodule.ApiTestCases, "failed to mark test case as unread", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to mark test case as unread")
		}

		return ctx.SendStatus(fiber.StatusNoContent)
	}
}
