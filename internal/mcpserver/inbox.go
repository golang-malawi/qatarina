package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/mark3labs/mcp-go/mcp"
)

func listMyInboxTool() mcp.Tool {
	opts := []mcp.ToolOption{
		mcp.WithDescription("List the test cases in the authenticated user's tester inbox: the test cases assigned " +
			"to them in test plans, newest plan first. Each entry is one test case in one test plan, with its " +
			"description, preconditions and environment. By default only work still to do is listed: test cases " +
			"without a closed result in plans that are not complete. To carry out the work, read each entry " +
			"(get_inbox_test_case gives the environment's base URL), perform the test, then record the outcome " +
			"with record_test_result using the entry's test_plan_id and id."),
		mcp.WithNumber("project_id", mcp.Description("Only list test cases of this project.")),
		mcp.WithNumber("test_plan_id", mcp.Description("Only list test cases in this test plan.")),
		mcp.WithNumber("environment_id", mcp.Description("Only list test cases whose plan runs against this environment.")),
		mcp.WithString("module", mcp.Description("Only list test cases of this feature or module.")),
		mcp.WithString("search", mcp.Description("Only list test cases whose title, code or module matches this text.")),
		mcp.WithBoolean("include_closed", mcp.Description("Also list test cases already closed and those in complete plans. Defaults to false.")),
	}
	opts = append(opts, pageParams()...)
	opts = append(opts,
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
	return mcp.NewTool("list_my_inbox", opts...)
}

func getInboxTestCaseTool() mcp.Tool {
	return mcp.NewTool("get_inbox_test_case",
		mcp.WithDescription("Get one test case from the authenticated user's inbox with everything needed to carry "+
			"it out: description, preconditions, test plan, and the environment with its base URL. Marks the "+
			"assignment as viewed, as opening it in the inbox does. Record the outcome with record_test_result."),
		mcp.WithString("test_case_id", mcp.Required(), mcp.Description("ID of the test case, as returned by list_my_inbox.")),
		mcp.WithNumber("test_plan_id", mcp.Description("ID of the test plan, as returned by list_my_inbox. "+
			"When omitted, the open assignment is used, or the latest one when all are closed.")),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
	)
}

type inboxListResponse struct {
	TestCases []schema.AssignedTestCase `json:"test_cases"`
	Page      int                       `json:"page"`
	PageSize  int                       `json:"page_size"`
	Total     int64                     `json:"total"`
	HasMore   bool                      `json:"has_more"`
}

func (s *Server) listMyInbox(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return mcp.NewToolResultError("not authenticated"), nil
	}
	projectID, err := optionalID(req, "project_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	testPlanID, err := optionalID(req, "test_plan_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	environmentID, err := optionalID(req, "environment_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	pageNum, pageSize := page(req)

	params := &schema.InboxFilterParams{
		UserID:        identity.UserID,
		PageSize:      pageSize,
		Page:          (pageNum - 1) * pageSize, // The service takes an offset
		IncludeClosed: req.GetBool("include_closed", false),
		EnvironmentID: int32(environmentID),
		TestPlanID:    testPlanID,
		Module:        strings.TrimSpace(req.GetString("module", "")),
		Search:        strings.TrimSpace(req.GetString("search", "")),
	}
	if projectID > 0 {
		if errResult := s.authorizeProject(ctx, projectID, services.PermProjectView); errResult != nil {
			return errResult, nil
		}
		params.Projects = []int32{int32(projectID)}
	} else {
		// Assignments outlive access, so only list those in projects the caller
		// can still see
		filter, errResult := s.visibleProjects(ctx)
		if errResult != nil {
			return errResult, nil
		}
		if !filter.All {
			params.Projects = filter.IDList()
			if len(params.Projects) == 0 {
				return jsonResult(inboxListResponse{TestCases: []schema.AssignedTestCase{}, Page: pageNum, PageSize: pageSize})
			}
		}
	}

	testCases, total, err := s.testCaseService.FindAllAssignedToUser(ctx, params)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(inboxListResponse{
		TestCases: testCases,
		Page:      pageNum,
		PageSize:  pageSize,
		Total:     total,
		HasMore:   int64(pageNum*pageSize) < total,
	})
}

type inboxTestCaseResponse struct {
	TestCase    schema.AssignedTestCase     `json:"test_case"`
	Environment *schema.EnvironmentResponse `json:"environment,omitempty"`
	// Whether a result can still be recorded with record_test_result
	CanRecordResult bool `json:"can_record_result"`
}

func (s *Server) getInboxTestCase(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return mcp.NewToolResultError("not authenticated"), nil
	}
	testCaseID, err := requireUUID(req, "test_case_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	testPlanID, err := optionalID(req, "test_plan_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	testCase, err := s.testCaseService.FindAssignedToUserByID(ctx, identity.UserID, testCaseID, testPlanID)
	if err == nil {
		// Assignments outlive access: someone removed from a private project
		// keeps their assignments but must no longer see its test cases
		_, err = s.accessService.Authorize(ctx, identity.UserID, testCase.ProjectID, services.PermProjectView)
		s.logAccessFailure(err)
	}
	if err != nil {
		if errors.Is(err, services.ErrNotFound) {
			if testPlanID > 0 {
				return mcp.NewToolResultError(fmt.Sprintf("test case %s is not in your inbox in test plan %d", testCaseID, testPlanID)), nil
			}
			return mcp.NewToolResultError(fmt.Sprintf("test case %s is not in your inbox", testCaseID)), nil
		}
		return mcp.NewToolResultError(err.Error()), nil
	}

	if err := s.testCaseService.MarkAssignedAsViewed(ctx, identity.UserID, testCase.ID, int64(testCase.TestPlanID)); err != nil {
		// Not worth failing the call over; the test case can still be carried out
		s.logger.Error("mcp", "failed to mark inbox test case as viewed", "testCaseID", testCase.ID, "error", err)
	} else {
		testCase.IsViewed = true
	}

	plan, err := s.testPlanService.GetOneTestPlan(ctx, int64(testCase.TestPlanID))
	if err != nil {
		return lookupError("test plan", testCase.TestPlanID, err), nil
	}
	accepts, err := s.planAcceptsResults(ctx, plan)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	res := inboxTestCaseResponse{
		TestCase:        *testCase,
		CanRecordResult: accepts && !testCase.IsDraft,
	}
	if testCase.EnvironmentID > 0 {
		env, err := s.environmentService.FindByID(ctx, int64(testCase.EnvironmentID))
		if err != nil {
			// The test case is still usable without its environment details
			s.logger.Error("mcp", "failed to load environment for inbox test case", "environmentID", testCase.EnvironmentID, "error", err)
		} else {
			res.Environment = env
		}
	}
	return jsonResult(res)
}
