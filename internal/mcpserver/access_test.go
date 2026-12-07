package mcpserver

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/mark3labs/mcp-go/mcp"
)

// fakeAccess answers access checks from fixed data. Methods the tests don't
// set up panic through the nil embedded interface.
type fakeAccess struct {
	services.AccessService
	// projects maps a project to the permissions the caller has on it; a
	// missing project doesn't exist or is private
	projects map[int64][]services.Permission
	// resources maps "<kind> <id>" to the project it belongs to
	resources map[string]int64
	err       error
	visible   services.ProjectFilter
}

func (f *fakeAccess) Authorize(_ context.Context, _, projectID int64, perm services.Permission) (*services.ProjectAccess, error) {
	if f.err != nil {
		return nil, f.err
	}
	granted, ok := f.projects[projectID]
	if !ok {
		return nil, services.ErrNotFound
	}
	if !slices.Contains(granted, perm) {
		return &services.ProjectAccess{ProjectID: projectID}, services.ErrForbidden
	}
	return &services.ProjectAccess{ProjectID: projectID}, nil
}

func (f *fakeAccess) ResolveProjectID(_ context.Context, kind services.ResourceKind, id string) (int64, error) {
	projectID, ok := f.resources[string(kind)+" "+id]
	if !ok {
		return 0, services.ErrNotFound
	}
	return projectID, nil
}

func (f *fakeAccess) VisibleProjects(context.Context, int64) (services.ProjectFilter, error) {
	return f.visible, f.err
}

type nopLogger struct{}

func (nopLogger) Debug(loggedmodule.Name, string, ...any) {}
func (nopLogger) Info(loggedmodule.Name, string, ...any)  {}
func (nopLogger) Warn(loggedmodule.Name, string, ...any)  {}
func (nopLogger) Error(loggedmodule.Name, string, ...any) {}

const (
	testCaseInViewable = "8a7b6c5d-0000-4000-8000-000000000001"
	testCaseInPrivate  = "8a7b6c5d-0000-4000-8000-000000000002"
	testRunInViewable  = "8a7b6c5d-0000-4000-8000-000000000003"
)

// newAccessTestServer returns a server whose caller can edit project 1, only
// view project 2, and can't see project 3. Its other services are nil, so a
// tool that gets past the access check panics.
func newAccessTestServer() *Server {
	return &Server{
		logger: nopLogger{},
		accessService: &fakeAccess{
			projects: map[int64][]services.Permission{
				// An editor
				1: {services.PermProjectView, services.PermTestCaseCreate, services.PermTestCaseUpdate,
					services.PermTestPlanCreate, services.PermTestPlanUpdate, services.PermTestRunExecute,
					services.PermCommentCreate, services.PermEnvironmentManage},
				// A viewer
				2: {services.PermProjectView},
			},
			resources: map[string]int64{
				"test case " + testCaseInViewable: 2,
				"test case " + testCaseInPrivate:  3,
				"test plan 20":                    2,
				"test plan 30":                    3,
				"test run " + testRunInViewable:   2,
			},
			visible: services.ProjectFilter{IDs: map[int64]struct{}{1: {}, 2: {}}},
		},
	}
}

func signedIn() context.Context {
	return withIdentity(context.Background(), &Identity{UserID: 42})
}

func toolRequest(args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}}
}

// errorText returns the text of a tool error, or "" when the result is nil.
func errorText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil {
		return ""
	}
	if !result.IsError {
		t.Fatal("expected an error result")
	}
	text, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %T", result.Content[0])
	}
	return text.Text
}

func TestAuthorizeProject(t *testing.T) {
	s := newAccessTestServer()
	tests := []struct {
		name      string
		projectID int64
		perm      services.Permission
		want      string
	}{
		{"editor can create test cases", 1, services.PermTestCaseCreate, ""},
		{"viewer can view", 2, services.PermProjectView, ""},
		{"viewer can't create test cases", 2, services.PermTestCaseCreate, "your role on project 2 does not allow this: it needs the test_case.create permission"},
		{"editor can't delete the project", 1, services.PermProjectDelete, "your role on project 1 does not allow this: it needs the project.delete permission"},
		{"private project looks missing", 3, services.PermProjectView, "project 3 not found"},
		{"missing project", 999, services.PermProjectView, "project 999 not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := errorText(t, s.authorizeProject(signedIn(), tt.projectID, tt.perm))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAuthorizeProjectFailures(t *testing.T) {
	s := newAccessTestServer()
	if got := errorText(t, s.authorizeProject(context.Background(), 1, services.PermProjectView)); got != "not authenticated" {
		t.Errorf("without identity: got %q", got)
	}
	s.accessService.(*fakeAccess).err = errors.New("connection refused")
	// Database details must not reach the client
	if got := errorText(t, s.authorizeProject(signedIn(), 1, services.PermProjectView)); got != "failed to check access to project 1" {
		t.Errorf("on failure: got %q", got)
	}
}

func TestAuthorizeResource(t *testing.T) {
	s := newAccessTestServer()
	tests := []struct {
		name string
		kind services.ResourceKind
		id   string
		perm services.Permission
		want string
	}{
		{"viewable test case", services.ResourceTestCase, testCaseInViewable, services.PermProjectView, ""},
		{"test case in a view-only project", services.ResourceTestCase, testCaseInViewable, services.PermTestCaseUpdate,
			"your role on project 2 does not allow this: it needs the test_case.update permission"},
		{"test case in a private project", services.ResourceTestCase, testCaseInPrivate, services.PermProjectView,
			"test case " + testCaseInPrivate + " not found"},
		{"missing test plan", services.ResourceTestPlan, "999", services.PermProjectView, "test plan 999 not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := errorText(t, s.authorizeResource(signedIn(), tt.kind, tt.id, tt.perm))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckInProject(t *testing.T) {
	s := newAccessTestServer()
	ctx := signedIn()
	if got := errorText(t, s.checkInProject(ctx, services.ResourceTestPlan, 20, 2)); got != "" {
		t.Errorf("plan in project: got %q", got)
	}
	if got := errorText(t, s.checkInProject(ctx, services.ResourceTestPlan, 0, 2)); got != "" {
		t.Errorf("no plan given: got %q", got)
	}
	// The error must not reveal which project the plan is in
	if got := errorText(t, s.checkInProject(ctx, services.ResourceTestPlan, 30, 1)); got != "test plan 30 is not in project 1" {
		t.Errorf("plan in another project: got %q", got)
	}
}

func TestOnlyVisible(t *testing.T) {
	items := []int64{1, 2, 3}
	identity := func(id int64) int64 { return id }
	if got := onlyVisible(items, services.ProjectFilter{All: true}, identity); len(got) != 3 {
		t.Errorf("super admin: got %v", got)
	}
	got := onlyVisible(items, services.ProjectFilter{IDs: map[int64]struct{}{2: {}}}, identity)
	if len(got) != 1 || got[0] != 2 {
		t.Errorf("filtered: got %v", got)
	}
}

// The tools must stop before reaching any service when access is denied; the
// test server's services are nil, so reaching one would panic.
func TestToolsCheckAccess(t *testing.T) {
	s := newAccessTestServer()
	tests := []struct {
		name    string
		handler func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)
		args    map[string]any
		want    string
	}{
		{"get_project on a private project", s.getProject, map[string]any{"project_id": 3}, "project 3 not found"},
		{"list_modules on a private project", s.listModules, map[string]any{"project_id": 3}, "project 3 not found"},
		{"get_test_case in a private project", s.getTestCase, map[string]any{"test_case_id": testCaseInPrivate},
			"test case " + testCaseInPrivate + " not found"},
		{"update_test_case as a viewer", s.updateTestCase, map[string]any{"test_case_id": testCaseInViewable, "title": "x"},
			"your role on project 2 does not allow this: it needs the test_case.update permission"},
		{"get_test_plan in a private project", s.getTestPlan, map[string]any{"test_plan_id": 30}, "test plan 30 not found"},
		{"add_test_plan_comment as a viewer", s.addTestPlanComment, map[string]any{"test_plan_id": 20, "content": "hi"},
			"your role on project 2 does not allow this: it needs the comment.create permission"},
		{"create_project_environment as a viewer", s.createProjectEnvironment, map[string]any{"project_id": 2, "name": "staging"},
			"your role on project 2 does not allow this: it needs the environment.manage permission"},
		{"add_test_case as a viewer", s.addTestCase, map[string]any{
			"project_id": 2, "title": "t", "description": "d", "feature_or_module": "m",
		}, "your role on project 2 does not allow this: it needs the test_case.create permission"},
		{"list_untested_cases with another project's plan", s.listUntestedCases, map[string]any{"project_id": 1, "test_plan_id": 30},
			"test plan 30 is not in project 1"},
		{"list_test_runs on a private project", s.listTestRuns, map[string]any{"project_id": 3}, "project 3 not found"},
		{"record_test_comment as a viewer", s.recordTestComment, map[string]any{"test_run_id": testRunInViewable, "content": "hi"},
			"your role on project 2 does not allow this: it needs the comment.create permission"},
		{"record_test_result as a viewer", s.recordTestResult, map[string]any{
			"test_plan_id": 20, "test_case_id": testCaseInViewable, "result": "passed", "actual_result": "ok",
		}, "your role on project 2 does not allow this: it needs the test_run.execute permission"},
		{"assign_test_cases as a viewer", s.assignTestCases, map[string]any{
			"project_id": 2, "test_plan_id": 20,
			"planned_tests": []any{map[string]any{"test_case_id": testCaseInViewable, "user_ids": []any{1}}},
		}, "your role on project 2 does not allow this: it needs the test_plan.update permission"},
		{"assign_test_cases with another project's plan", s.assignTestCases, map[string]any{
			"project_id": 1, "test_plan_id": 30,
			"planned_tests": []any{map[string]any{"test_case_id": testCaseInViewable, "user_ids": []any{1}}},
		}, "test plan 30 is not in project 1"},
		{"list_my_inbox on a private project", s.listMyInbox, map[string]any{"project_id": 3}, "project 3 not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := tt.handler(signedIn(), toolRequest(tt.args))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := errorText(t, result); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestListMyInboxWithNoVisibleProjects(t *testing.T) {
	s := newAccessTestServer()
	s.accessService.(*fakeAccess).visible = services.ProjectFilter{IDs: map[int64]struct{}{}}
	// No project is visible, so the tool answers without querying assignments
	result, err := s.listMyInbox(signedIn(), toolRequest(map[string]any{}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %v", result.Content)
	}
	text := result.Content[0].(mcp.TextContent).Text
	if want := `{"test_cases":[],"page":1,"page_size":20,"total":0,"has_more":false}`; text != want {
		t.Errorf("got %s, want %s", text, want)
	}
}
