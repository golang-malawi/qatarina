package schema

import (
	"context"
	"database/sql"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
)

// CreateTestPlan request to create a new test plan with tests assigned to specific users
type CreateTestPlan struct {
	ProjectID      int64                     `json:"project_id" validate:"required"`
	Kind           string                    `json:"kind" validate:"required"`
	Description    string                    `json:"description" validate:"required"`
	StartAt        time.Time                 `json:"start_at" validate:"required"`
	ScheduledEndAt time.Time                 `json:"scheduled_end_at" validate:"required"`
	AssignedToID   int64                     `json:"assigned_to_id" validate:"-"`
	CreatedByID    int64                     `json:"created_by_id" validate:"-"`
	UpdatedByID    int64                     `json:"updated_by_id" validate:"-"`
	EnvironmentID  int64                     `json:"environment_id" validate:"-"`
	PlannedTests   []TestCaseAssignment      `json:"planned_tests" validate:"omitempty,dive"`
	AllTestCases   *ProjectTestCaseSelection `json:"all_test_cases,omitempty" validate:"omitempty"`
}

// ProjectTestCaseSelection selects all the test cases of a project (optionally
// narrowed by a search filter) for a test plan. Test cases also listed in
// planned_tests keep the testers given there instead of these UserIDs.
type ProjectTestCaseSelection struct {
	// Testers assigned to each of the selected test cases
	UserIDs []int64 `json:"user_ids" validate:"required,min=1,max=100"`
	// Same filter as the project test case list (matches title or code)
	Search string `json:"search,omitempty"`
	// Test cases the user deselected
	ExcludedTestCaseIDs []string `json:"excluded_test_case_ids,omitempty" validate:"omitempty,dive,uuid"`
}

type TestCaseAssignment struct {
	TestCaseID string  `json:"test_case_id"`
	UserIDs    []int64 `json:"user_ids"`
	// Urgency of the test case within the plan (low, medium, high, urgent). When blank
	// an existing urgency is kept, otherwise it defaults to medium
	Urgency string `json:"urgency,omitempty" validate:"omitempty,oneof=low medium high urgent"`
}

type AssignTestsToPlanRequest struct {
	ProjectID int64 `json:"project_id" validate:"required"`
	PlanID    int64 `json:"test_plan_id" validate:"required"`
	// Required unless all_test_cases is set
	PlannedTests []TestCaseAssignment      `json:"planned_tests" validate:"required_without=AllTestCases,max=100,dive"`
	AllTestCases *ProjectTestCaseSelection `json:"all_test_cases,omitempty" validate:"omitempty"`
}

type BatchAssignTestCasesToPlanRequest struct {
	ProjectID   int64    `json:"project_id" validate:"required"`
	PlanID      int64    `json:"test_plan_id" validate:"required"`
	TestCaseIDs []string `json:"test_case_ids" validate:"required,min=1,max=100"`
	UserIDs     []int64  `json:"user_ids" validate:"required,min=1,max=100"`
	Urgency     string   `json:"urgency,omitempty" validate:"omitempty,oneof=low medium high urgent"`
}

type UpdateTestPlanCaseUrgencyRequest struct {
	Urgency string `json:"urgency" validate:"required,oneof=low medium high urgent"`
}

// TesterProgress is how far one tester is through their test cases on a test plan.
// A test case counts as tested once a result has been recorded for it at least once,
// by the tester or by someone else on their behalf, and as reviewed once the plan
// owner has closed one of those recordings.
type TesterProgress struct {
	TesterID       int64  `json:"tester_id"`
	TesterName     string `json:"tester_name"`
	AssignedCount  int64  `json:"assigned_count"`
	TestedCount    int64  `json:"tested_count"`
	AwaitingReview int64  `json:"awaiting_review_count"`
	ReviewedCount  int64  `json:"reviewed_count"`
}

type TesterProgressListResponse struct {
	Testers []TesterProgress `json:"testers"`
}

type TestPlanResponseItem struct {
	ID              int64  `json:"id"`
	ProjectID       int32  `json:"project_id"`
	EnvironmentID   int32  `json:"environment_id"`
	AssignedToID    int32  `json:"assigned_to_id"`
	CreatedByID     int32  `json:"created_by_id"`
	UpdatedByID     int32  `json:"updated_by_id"`
	Kind            string `json:"kind"`
	Description     string `json:"description"`
	StartAt         string `json:"start_at"`
	ClosedAt        string `json:"closed_at"`
	ScheduledEndAt  string `json:"scheduled_end_at"`
	NumTestCases    int32  `json:"num_test_cases"`
	NumFailures     int32  `json:"num_failures"`
	PassedCount     int64  `json:"passed_count"`
	FailedCount     int64  `json:"failed_count"`
	PendingCount    int64  `json:"pending_count"`
	AssignedTesters int64  `json:"assigned_testers"`
	// Assignments counts each test case assigned to each tester, TestedAssignments
	// those the tester has recorded at least once
	Assignments       int64 `json:"assignments"`
	TestedAssignments int64 `json:"tested_assignments"`
	IsComplete        bool  `json:"is_complete"`
	IsLocked          bool  `json:"is_locked"`
	HasReport         bool  `json:"has_report"`
	// The latest report generated for the test plan, only set when fetching one test plan
	ReportID  string                 `json:"report_id,omitempty"`
	CreatedAt string                 `json:"created_at"`
	UpdatedAt string                 `json:"updated_at"`
	TestCases []TestCaseResponseItem `json:"test_cases"`
}

func NewTestPlanListResponse(items []dbsqlc.TestPlan, queries *dbsqlc.Queries, ctx context.Context) []TestPlanResponseItem {
	res := make([]TestPlanResponseItem, 0)
	for _, e := range items {
		stats, _ := queries.GetTestPlanRunStats(ctx, sql.NullInt32{Int32: int32(e.ID), Valid: true})
		res = append(res, TestPlanResponseItem{
			ID:                e.ID,
			ProjectID:         e.ProjectID,
			EnvironmentID:     e.EnvironmentID.Int32,
			AssignedToID:      e.AssignedToID,
			CreatedByID:       e.CreatedByID,
			UpdatedByID:       e.UpdatedByID,
			Kind:              string(e.Kind),
			Description:       e.Description.String,
			StartAt:           e.StartAt.Time.Format(time.DateTime),
			ScheduledEndAt:    e.ScheduledEndAt.Time.Format(time.DateTime),
			ClosedAt:          e.ClosedAt.Time.Format(time.DateTime),
			NumTestCases:      e.NumTestCases,
			PassedCount:       stats.PassedCount,
			FailedCount:       stats.FailedCount,
			PendingCount:      stats.PendingCount,
			AssignedTesters:   stats.AssignedTestersCount,
			Assignments:       stats.AssignmentsCount,
			TestedAssignments: stats.TestedAssignmentsCount,
			IsComplete:        e.IsComplete.Bool,
			IsLocked:          e.IsLocked.Bool,
			HasReport:         e.HasReport.Bool,
			CreatedAt:         e.CreatedAt.Time.Format(time.DateTime),
			UpdatedAt:         e.UpdatedAt.Time.Format(time.DateTime),
		})
	}
	return res
}

type TestPlanListResponse struct {
	TestPlans []TestPlanResponseItem `json:"test_plans"`
}

// UpdateTestPlan is the request body for editing a test plan. Every field is optional;
// fields left out keep their current value. Progress, status and assignments can't be
// changed here (a plan is closed with the close endpoint).
type UpdateTestPlan struct {
	Kind           *string    `json:"kind,omitempty"`
	Description    *string    `json:"description,omitempty"`
	EnvironmentID  *int64     `json:"environment_id,omitempty"`
	StartAt        *time.Time `json:"start_at,omitempty"`
	ScheduledEndAt *time.Time `json:"scheduled_end_at,omitempty"`
}

type TestCaseResponseItem struct {
	ID                   string           `json:"id"`
	Code                 string           `json:"code"`
	Title                string           `json:"title"`
	Priority             string           `json:"priority"`
	Urgency              string           `json:"urgency"`
	IsAssignedToTestPlan bool             `json:"is_assigned_to_test_plan"`
	TestPlan             *TestPlanSummary `json:"test_plan,omitempty"`
	AssignedTesterIDs    []int64          `json:"assigned_tester_ids"`
}

type TestPlanSummary struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ChangeEnvironmentRequest struct {
	EnvironmentID int64 `json:"environment_id" validate:"required"`
}

// CreateComment is the request body for adding a comment to a test plan.
// TestPlanID and UserID are set by the handler, not required in the body:
// the plan always comes from the :testPlanID route parameter (a different
// test_plan_id in the body is rejected) and the user is the signed-in user.
type CreateComment struct {
	TestPlanID      int64   `json:"test_plan_id" validate:"-"`
	ParentCommentID *string `json:"parent_comment_id,omitempty"`
	UserID          int64   `json:"user_id" validate:"-"`
	// Content may be empty when the comment only carries attachments
	Content       string   `json:"content"`
	AttachmentIDs []string `json:"attachment_ids,omitempty" validate:"max=10,dive,uuid"`
}

// UpdateComment replaces the content of a comment. AttachmentIDs lists every attachment the
// comment should keep: existing ones left out are deleted and newly uploaded ones are linked.
type UpdateComment struct {
	// Content may be empty when the comment only carries attachments
	Content       string   `json:"content"`
	AttachmentIDs []string `json:"attachment_ids" validate:"max=10,dive,uuid"`

	CommentID  string `json:"-"`
	TestPlanID int64  `json:"-"`
	UserID     int64  `json:"-"`
}

// CommentReaction is one person's emoji reaction to a comment
type CommentReaction struct {
	Emoji    string `json:"emoji"`
	UserID   int64  `json:"user_id"`
	UserName string `json:"user_name"`
}

// SetCommentReaction sets the signed-in user's reaction, replacing any earlier one
type SetCommentReaction struct {
	Emoji string `json:"emoji" validate:"required,max=16"`
}

type CommentAttachment struct {
	ID          string `json:"id"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	FileSize    int64  `json:"file_size"`
	CreatedAt   string `json:"created_at"`
}

type CommentResponseItem struct {
	ID              string                `json:"id"`
	TestPlanID      int64                 `json:"test_plan_id"`
	ParentCommentID *string               `json:"parent_comment_id,omitempty"`
	UserID          int64                 `json:"user_id"`
	UserName        string                `json:"user_name"`
	Content         string                `json:"content"`
	Attachments     []CommentAttachment   `json:"attachments,omitempty"`
	Reactions       []CommentReaction     `json:"reactions,omitempty"`
	Replies         []CommentResponseItem `json:"replies,omitempty"`
	CreatedAt       string                `json:"created_at"`
	UpdatedAt       string                `json:"updated_at"`
}

type CommentListResponse struct {
	Comments   []CommentResponseItem `json:"comments"`
	Pagination *Pagination           `json:"pagination,omitempty"`
}

// UpdateTestPlanDetails changes the editable details of a test plan. Nil fields
// keep their current value.
type UpdateTestPlanDetails struct {
	ID             int64
	UpdatedByID    int64
	Kind           *string
	Description    *string
	EnvironmentID  *int64
	StartAt        *time.Time
	ScheduledEndAt *time.Time
}