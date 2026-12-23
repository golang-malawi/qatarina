package schema

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
)

type TestRunRequest struct {
	ProjectID     int32  `json:"project_id" validate:"required"`
	TestPlanID    int32  `json:"test_plan_id" validate:"required"`
	TestCaseID    string `json:"test_case_id" validate:"required"`
	OwnerID       int32  `json:"owner_id" validate:"required"`
	TestedByID    int32  `json:"tested_by_id" validate:"required"`
	AssignedToID  int32  `json:"assigned_to_id" validate:"-"`
	Code          string `json:"code"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	EnvironmentID int32  `json:"environment_id"`
	Runner        string `json:"runner,omitempty"`      // "basi", "playwright", "cypress", "browseruse"
	ScriptPath    string `json:"script_path,omitempty"` // optional; used for "playwright" and "cypress" runner types
	// Feedback fields (optional) - for recording results at creation time
	ActualResult   *string              `json:"actual_result,omitempty"`
	ExpectedResult *string              `json:"expected_result,omitempty"`
	Notes          *string              `json:"notes,omitempty"`
	ResultState    *dbsqlc.TestRunState `json:"result_state,omitempty"` // passed, failed, or leave nil for pending
	TestedOn       *time.Time           `json:"tested_on,omitempty"`
}

type BulkCommitTestResults struct {
	UserID      int64                 `json:"-"`
	TestResults []CommitTestRunResult `json:"test_results" validate:"required,min=1,max=100"`
}

type CommitTestRunResult struct {
	UserID    int64  `json:"-"`
	TestRunID string `json:"test_run_id" validate:"required"`
	// SubmissionID identifies one execution so retries do not create duplicate history.
	SubmissionID   string    `json:"submission_id,omitempty"`
	Notes          string    `json:"notes,omitempty"`
	IsClosed       bool      `json:"is_closed"`
	TestedOn       time.Time `json:"tested_on" validate:"required"`
	ActualResult   string    `json:"actual_result" validate:"required"`
	ExpectedResult string    `json:"expected_result"`
	// State is the result of the test run
	State         dbsqlc.TestRunState `json:"result_state" validate:"required"`
	EnvironmentID int32               `json:"environment_id,omitempty"`
}

type UpdateTestRunRequest struct {
	ResultState    *dbsqlc.TestRunState `json:"result_state,omitempty"`
	ActualResult   *string              `json:"actual_result,omitempty"`
	ExpectedResult *string              `json:"expected_result,omitempty"`
	Notes          *string              `json:"notes,omitempty"`
	EnvironmentID  *int32               `json:"environment_id,omitempty"`
	TestedOn       *time.Time           `json:"tested_on,omitempty"`
	IsClosed       *bool                `json:"is_closed,omitempty"`
}

// NewFoundIssuesRequest contains list of issues which basically translates to "failed test cases/runs"
type NewFoundIssuesRequest struct {
	// TestPlanID can be nil or 0, when this happens Tests are linked to Default Test Plan if available
	TestPlanID int64  `json:"test_plan_id" validate:"-"`
	UserID     int64  `json:"-"`
	TestedOn   string `json:"tested_on" validate:"required"`
	Issues     []CommitTestRunResult
}

func ParseIssuesFromMarkdownList(userID int64, testDate time.Time, content string) ([]CommitTestRunResult, error) {
	if content == "" {
		return nil, fmt.Errorf("checklist content cannot be nil")
	}
	items := strings.Split(content, "\n")

	testRuns := make([]CommitTestRunResult, 0)
	for _, entry := range items {

		entryNormalized := strings.Replace(entry, "-", "", 1)
		entryNormalized = strings.Replace(entryNormalized, "*", "", 1)
		entryNormalized = strings.TrimSpace(entryNormalized)

		item := CommitTestRunResult{
			UserID:         userID,
			TestRunID:      "",
			Notes:          entryNormalized,
			IsClosed:       false,
			TestedOn:       testDate,
			ActualResult:   entryNormalized,
			ExpectedResult: "Expected different behavior",
			State:          dbsqlc.TestRunStateFailed,
		}
		testRuns = append(testRuns, item)
	}

	return testRuns, nil
}

type TestRunSummary struct {
	ID         string `json:"id"`
	ProjectID  int64  `json:"project_id"`
	TestPlanID int64  `json:"test_plan_id"`
}

type TestRunListResponse struct {
	TestRuns []TestRunResponse `json:"test_runs"`
}

type ExecuteTestRunRequest struct {
	ID             string `json:"id" validate:"required"`
	Result         string `json:"result" validate:"required"`
	Status         string `json:"status" validate:"required"`
	ExecutedBy     int64  `json:"-"`
	Notes          string `json:"notes,omitempty"`
	ExpectedResult string `json:"expected_result"`
	EnvironmentID  int32  `json:"environment_id"`
}

type TestRunResponse struct {
	ID              string `json:"id"`
	ProjectID       int64  `json:"project_id"`
	TestPlanID      int64  `json:"test_plan_id"`
	TestCaseID      string `json:"test_case_id"`
	TestedByID      int32  `json:"tested_by_id"`
	AssignedToID    int32  `json:"assigned_to_id,omitempty"`
	Code            string `json:"code"`
	ResultState     string `json:"result_state"`
	IsClosed        bool   `json:"is_closed"`
	Notes           string `json:"notes"`
	ActualResult    string `json:"actual_result"`
	ExpectedResult  string `json:"expected_result"`
	TestedOn        string `json:"tested_on"`
	TestCaseTitle   string `json:"test_case_title"`
	ExecutedBy      string `json:"executed_by"`
	EnvironmentID   int32  `json:"environment_id"`
	LatestResultID  string `json:"latest_result_id,omitempty"`
	AttachmentCount int32  `json:"attachment_count,omitempty"`
}

func NewTestRunResponseFromRow(tr dbsqlc.ListTestRunsByPlanRow) TestRunResponse {
	return TestRunResponse{
		ID:              tr.ID.String(),
		ProjectID:       int64(tr.ProjectID),
		TestPlanID:      int64(tr.TestPlanID.Int32),
		TestCaseID:      tr.TestCaseID.String(),
		TestedByID:      tr.TestedByID.Int32,
		AssignedToID:    tr.AssignedToID.Int32,
		Code:            tr.Code,
		ResultState:     string(tr.ResultState),
		IsClosed:        tr.IsClosed.Valid && tr.IsClosed.Bool,
		Notes:           tr.Notes,
		ActualResult:    tr.ActualResult.String,
		ExpectedResult:  tr.ExpectedResult.String,
		TestedOn:        tr.TestedOn.Format(time.DateTime),
		TestCaseTitle:   tr.TestCaseTitle,
		ExecutedBy:      tr.ExecutedBy.String,
		EnvironmentID:   tr.EnvironmentID.Int32,
		LatestResultID:  tr.LatestResultID.String(),
		AttachmentCount: int32(tr.AttachmentCount),
	}
}

func NewTestRunResponseFromEntity(tr *dbsqlc.TestRun) TestRunResponse {
	return TestRunResponse{
		ID:             tr.ID.String(),
		ProjectID:      int64(tr.ProjectID),
		TestPlanID:     int64(tr.TestPlanID.Int32),
		TestCaseID:     tr.TestCaseID.String(),
		TestedByID:     tr.TestedByID.Int32,
		AssignedToID:   tr.AssignedToID.Int32,
		Code:           tr.Code,
		ResultState:    string(tr.ResultState),
		IsClosed:       tr.IsClosed.Valid && tr.IsClosed.Bool,
		Notes:          tr.Notes,
		ActualResult:   tr.ActualResult.String,
		ExpectedResult: tr.ExpectedResult.String,
		TestedOn:       tr.TestedOn.Format(time.DateTime),
		TestCaseTitle:  "",
		ExecutedBy:     "",
		EnvironmentID:  tr.EnvironmentID.Int32,
	}
}

// CommitTestRunResponse is a TestRunResponse plus the ID of the result row
// created by the commit, which attachments are uploaded against.
type CommitTestRunResponse struct {
	TestRunResponse
	ResultID string `json:"result_id"`
}

type AttachmentRequest struct {
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	Content     io.Reader `json:"content"`
	UploadedBy  int64     `json:"-"`
}

type AttachmentResponse struct {
	ID         string `json:"id"`
	FileName   string `json:"file_name"`
	FileType   string `json:"file_type"`
	FileSize   int64  `json:"file_size"`
	StorageUrl string `json:"storage_url"`
}

// TestRunFilter narrows a project's test runs. Zero values do not filter.
type TestRunFilter struct {
	ProjectID   int64
	TestPlanID  int64
	TestCaseID  string
	ResultState string
	Limit       int
	Offset      int
}

// TestRunListItem is a test run together with the test case and tester it belongs to
type TestRunListItem struct {
	ID             string `json:"id"`
	ProjectID      int64  `json:"project_id"`
	TestPlanID     int64  `json:"test_plan_id"`
	TestCaseID     string `json:"test_case_id"`
	TestCaseCode   string `json:"test_case_code"`
	TestCaseTitle  string `json:"test_case_title"`
	TestedByID     int64  `json:"tested_by_id"`
	TestedBy       string `json:"tested_by"`
	AssignedToID   int64  `json:"assigned_to_id"`
	ResultState    string `json:"result_state"`
	IsClosed       bool   `json:"is_closed"`
	Notes          string `json:"notes"`
	ActualResult   string `json:"actual_result"`
	ExpectedResult string `json:"expected_result"`
	TestedOn       string `json:"tested_on"`
	EnvironmentID  int64  `json:"environment_id"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

// TestRunResultItem is one result recorded against a test run
type TestRunResultItem struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	Result         string `json:"result"`
	Notes          string `json:"notes"`
	ExecutedByID   int64  `json:"executed_by_id"`
	ExecutedByName string `json:"executed_by_name"`
	ExecutedAt     string `json:"executed_at"`
}

// TestRunComment is a comment left on a test run
type TestRunComment struct {
	ID         int64  `json:"id"`
	TestRunID  string `json:"test_run_id"`
	AuthorID   int64  `json:"author_id"`
	AuthorName string `json:"author_name,omitempty"`
	Content    string `json:"content"`
	CreatedAt  string `json:"created_at"`
}
