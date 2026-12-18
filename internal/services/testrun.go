package services

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"time"

	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/google/uuid"
	"github.com/spf13/afero"
)

type TestRunService interface {
	FindAll(context.Context) ([]dbsqlc.TestRun, error)
	DeleteByID(context.Context, string) error
	Update(ctx context.Context, testRunID string, request *schema.UpdateTestRunRequest, grants ...TestRunUpdateGrant) (*dbsqlc.TestRun, error)
	FindAllByProjectID(context.Context, int64) ([]dbsqlc.TestRun, error)
	Commit(context.Context, *schema.CommitTestRunResult) (*dbsqlc.TestRun, error)
	CommitWithResultID(context.Context, *schema.CommitTestRunResult) (*dbsqlc.TestRun, string, error)
	CommitBulk(context.Context, *schema.BulkCommitTestResults) (bool, error)
	Create(context.Context, *schema.TestRunRequest) (*dbsqlc.TestRun, error)
	CheckTestCaseExecutionEligibility(context.Context, string, int32) error
	GetOneTestRun(context.Context, string) (*dbsqlc.TestRun, error)
	// CreateFromFailedTest records tests without necessarily first creating TestCases.
	//
	// A common use case for Quality Assurance process is reporting things, right now,
	// having to wait for a scheduled Test Plan/Session. This function covers the scenario
	// where Testers need to just record "Issues" (TODO: reconsider the terminology)
	// This allows Testers to record failed tests which get backlinked to default test plan or
	// a specific test plan if specified
	CreateFromFoundIssues(context.Context, *schema.NewFoundIssuesRequest)
	Execute(ctx context.Context, request *schema.ExecuteTestRunRequest) (*dbsqlc.TestRun, string, error)
	IsTestPlanActive(ctx context.Context, planID int64) (bool, error)
	IsTestCaseActive(ctx context.Context, caseID string) (bool, error)
	CloseTestRun(ctx context.Context, testRunID string) (*dbsqlc.TestRun, error)
	SubscribeToLogs(runID string) (<-chan schema.RunnerMessage, error)
	PublishLog(runID string, msg schema.RunnerMessage) error
	SaveAttachment(ctx context.Context, resultID string, uploadedBy int64, file *schema.AttachmentRequest) (*schema.AttachmentResponse, error)
	GetAttachments(ctx context.Context, resultID string) ([]schema.AttachmentResponse, error)
	// FindFiltered lists a project's test runs, most recently updated first
	FindFiltered(ctx context.Context, filter schema.TestRunFilter) ([]schema.TestRunListItem, error)
	// FindResults lists every result recorded against a test run, newest first
	FindResults(ctx context.Context, testRunID string) ([]schema.TestRunResultItem, error)
	// CreateComment adds a comment to a test run
	CreateComment(ctx context.Context, testRunID string, authorID int64, content string) (*schema.TestRunComment, error)
	// ListComments lists a test run's comments, oldest first
	ListComments(ctx context.Context, testRunID string) ([]schema.TestRunComment, error)
}

var (
	ErrTestRunClosed          = errors.New("test run is closed")
	ErrTestCaseClosed         = errors.New("test case is closed in its plan")
	ErrDuplicateTestRunInBulk = errors.New("duplicate test_run_id in bulk commit")
	ErrInvalidSubmissionID    = errors.New("invalid submission_id")
	ErrTestRunEnvironment     = errors.New("environment does not belong to the test run's project")
	ErrTestRunGrantChanged    = errors.New("test run assignment or tester changed while the edit was in progress")
)

type TestRunUpdateGrant struct {
	UserID               int64
	TestedByID           int32
	AssignedToID         int32
	HasExecutePermission bool
}

type testRunService struct {
	db          *sql.DB
	queries     *dbsqlc.Queries
	logger      logging.Logger
	storage     afero.Fs
	maxFileSize int64

	subscribers map[string][]chan schema.RunnerMessage
}

func NewTestRunService(db *sql.DB, conn *dbsqlc.Queries, logger logging.Logger, storage afero.Fs, maxFileSize int64) TestRunService {
	return &testRunService{
		db:          db,
		queries:     conn,
		logger:      logger,
		storage:     storage,
		maxFileSize: maxFileSize,
		subscribers: make(map[string][]chan schema.RunnerMessage),
	}
}

// Create implements TestRunService
func (t *testRunService) Create(ctx context.Context, request *schema.TestRunRequest) (*dbsqlc.TestRun, error) {
	id := uuid.New()

	testCaseID, err := uuid.Parse(request.TestCaseID)
	if err != nil {
		return nil, fmt.Errorf("invalid test case id: %w", err)
	}

	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	queries := dbsqlc.New(tx)
	if err := ensureNotInFrozenModules(ctx, queries, []uuid.UUID{testCaseID}); err != nil {
		return nil, err
	}
	if err := ensureNotDrafts(ctx, queries, []uuid.UUID{testCaseID}); err != nil {
		return nil, err
	}
	isDraft, err := queries.LockTestCaseForUpdate(ctx, testCaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to lock test case eligibility: %w", err)
	}
	if isDraft.Valid && isDraft.Bool {
		return nil, ErrTestCaseDraft
	}

	// Determine result state: use provided state, or default to pending if no feedback provided
	resultState := dbsqlc.TestRunStatePending
	if request.ResultState != nil {
		resultState = *request.ResultState
	}

	var planID sql.NullInt32
	if request.TestPlanID > 0 {
		if err := ensureTestPlanNotLocked(ctx, queries, int64(request.TestPlanID)); err != nil {
			return nil, err
		}
		planID = sql.NullInt32{Int32: request.TestPlanID, Valid: true}
	} else {
		planID = sql.NullInt32{Valid: false}
	}

	_, err = queries.CreateNewTestRun(ctx, dbsqlc.CreateNewTestRunParams{
		ID:            id,
		ProjectID:     request.ProjectID,
		TestPlanID:    planID,
		TestCaseID:    testCaseID,
		OwnerID:       request.OwnerID,
		TestedByID:    common.NewNullInt32(request.TestedByID),
		AssignedToID:  common.NewNullInt32(request.AssignedToID),
		Code:          request.Code,
		CreatedAt:     common.NullTime(time.Now()),
		UpdatedAt:     common.NullTime(time.Now()),
		EnvironmentID: common.NewNullInt32(request.EnvironmentID),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create test run: %w", err)
	}

	run, err := queries.GetTestRun(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch created test run: %w", err)
	}

	// If feedback is provided (actual_result or result_state), record it immediately
	if request.ActualResult != nil || request.ResultState != nil {
		testedOn := time.Now().UTC()
		if request.TestedOn != nil {
			testedOn = *request.TestedOn
		}

		// Extract pointer values with defaults
		actualResult := ""
		if request.ActualResult != nil {
			actualResult = *request.ActualResult
		}
		expectedResult := ""
		if request.ExpectedResult != nil {
			expectedResult = *request.ExpectedResult
		}
		notes := ""
		if request.Notes != nil {
			notes = *request.Notes
		}

		// Prepare commit data with feedback
		commitRequest := &schema.CommitTestRunResult{
			UserID:         int64(request.TestedByID),
			TestRunID:      id.String(),
			ActualResult:   actualResult,
			ExpectedResult: expectedResult,
			Notes:          notes,
			State:          resultState,
			TestedOn:       testedOn,
			IsClosed:       false,
		}

		submissionID, err := parseCommitSubmissionID(commitRequest)
		if err != nil {
			return nil, err
		}
		run, _, err = t.commitTestRunResult(ctx, queries, run, commitRequest, submissionID)
		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &run, nil
}

// FindAll implements TestRunService.
func (t *testRunService) FindAll(ctx context.Context) ([]dbsqlc.TestRun, error) {
	return t.queries.ListTestRuns(ctx)
}

// Update changes execution details and records result corrections as submission
// history. It is used after a run has already been submitted and may also reopen a run.
func (t *testRunService) Update(ctx context.Context, testRunID string, request *schema.UpdateTestRunRequest, grants ...TestRunUpdateGrant) (*dbsqlc.TestRun, error) {
	id, err := uuid.Parse(testRunID)
	if err != nil {
		return nil, fmt.Errorf("invalid test run id: %w", err)
	}

	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	queries := dbsqlc.New(tx)
	run, err := queries.GetTestRunForUpdate(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(grants) > 0 {
		grant := grants[0]
		testedByID := int32(0)
		if run.TestedByID.Valid {
			testedByID = run.TestedByID.Int32
		}
		assignedToID := int32(0)
		if run.AssignedToID.Valid {
			assignedToID = run.AssignedToID.Int32
		}
		if testedByID != grant.TestedByID || assignedToID != grant.AssignedToID {
			return nil, ErrTestRunGrantChanged
		}
		if run.IsClosed.Valid && run.IsClosed.Bool && !grant.HasExecutePermission {
			return nil, ErrTestRunClosed
		}
	}
	if run.TestPlanID.Valid {
		if err := ensureTestPlanNotLocked(ctx, queries, int64(run.TestPlanID.Int32)); err != nil {
			return nil, err
		}
	}
	if request.EnvironmentID != nil && *request.EnvironmentID != 0 {
		env, err := queries.GetEnvironment(ctx, int32(*request.EnvironmentID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrTestRunEnvironment
			}
			return nil, fmt.Errorf("failed to load environment: %w", err)
		}
		if !env.ProjectID.Valid || env.ProjectID.Int32 != run.ProjectID {
			return nil, ErrTestRunEnvironment
		}
	}

	if request.ResultState != nil {
		run.ResultState = *request.ResultState
	}
	if request.ActualResult != nil {
		run.ActualResult = common.NullString(*request.ActualResult)
	}
	if request.ExpectedResult != nil {
		run.ExpectedResult = common.NullString(*request.ExpectedResult)
	}
	if request.Notes != nil {
		run.Notes = *request.Notes
	}
	if request.EnvironmentID != nil {
		run.EnvironmentID = common.NewNullInt32(*request.EnvironmentID)
	}
	if request.TestedOn != nil {
		run.TestedOn = *request.TestedOn
	}
	if request.IsClosed != nil {
		run.IsClosed = common.NewNullBool(*request.IsClosed)
	}
	run.UpdatedAt = common.NullTime(time.Now())
	isClosed := run.IsClosed.Valid && run.IsClosed.Bool
	testedOn := run.TestedOn
	if testedOn.IsZero() {
		testedOn = time.Now()
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE test_runs SET
			result_state = $1,
			is_closed = $2,
			notes = $3,
			tested_on = $4,
			actual_result = $5,
			expected_result = $6,
			environment_id = $7,
			updated_at = $8
		WHERE id = $9`,
		run.ResultState,
		isClosed,
		run.Notes,
		testedOn,
		run.ActualResult,
		run.ExpectedResult,
		run.EnvironmentID,
		time.Now(),
		run.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update test run: %w", err)
	}
	if len(grants) > 0 && (request.ResultState != nil || request.ActualResult != nil || request.Notes != nil) {
		grant := grants[0]
		executedAt := run.TestedOn
		if executedAt.IsZero() {
			executedAt = time.Now()
		}
		_, err = queries.InsertTestRunResult(ctx, dbsqlc.InsertTestRunResultParams{
			ID:           uuid.New(),
			TestRunID:    run.ID,
			SubmissionID: uuid.NullUUID{UUID: uuid.New(), Valid: true},
			Status:       run.ResultState,
			Result:       run.ActualResult.String,
			Notes:        common.NullString(run.Notes),
			ExecutedBy:   common.NewNullInt32(int32(grant.UserID)),
			ExecutedAt:   executedAt,
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		})
		if err != nil {
			return nil, fmt.Errorf("failed to record test run correction: %w", err)
		}
	}

	run, err = queries.GetTestRun(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &run, nil
}

// FindAllByProjectID implements TestRunService.
func (t *testRunService) FindAllByProjectID(ctx context.Context, projectID int64) ([]dbsqlc.TestRun, error) {
	return t.queries.ListTestRunsByProject(ctx, int32(projectID))
}

// Commit implements TestRunService.
func (t *testRunService) Commit(ctx context.Context, request *schema.CommitTestRunResult) (*dbsqlc.TestRun, error) {
	testRun, _, err := t.CommitWithResultID(ctx, request)
	return testRun, err
}

// CommitWithResultID implements TestRunService. It also returns the ID of the
// test_run_results row it creates, so attachments can be linked to it.
func (t *testRunService) CommitWithResultID(ctx context.Context, request *schema.CommitTestRunResult) (*dbsqlc.TestRun, string, error) {
	submissionID, err := parseCommitSubmissionID(request)
	if err != nil {
		return nil, "", err
	}

	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()

	queries := dbsqlc.New(tx)
	runID := uuid.MustParse(request.TestRunID)
	testRun, err := queries.GetTestRun(ctx, runID)
	if err != nil {
		return nil, "", err
	}
	if _, err := queries.LockTestCaseForUpdate(ctx, testRun.TestCaseID); err != nil {
		return nil, "", fmt.Errorf("failed to lock test case eligibility: %w", err)
	}
	testRun, err = queries.GetTestRunForUpdate(ctx, runID)
	if err != nil {
		return nil, "", err
	}

	testRun, resultID, err := t.commitTestRunResult(ctx, queries, testRun, request, submissionID)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	return &testRun, resultID, nil
}

func parseCommitSubmissionID(request *schema.CommitTestRunResult) (uuid.UUID, error) {
	if request.SubmissionID == "" {
		submissionID := uuid.New()
		request.SubmissionID = submissionID.String()
		return submissionID, nil
	}
	submissionID, err := uuid.Parse(request.SubmissionID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: %v", ErrInvalidSubmissionID, err)
	}
	return submissionID, nil
}

func (t *testRunService) commitTestRunResult(
	ctx context.Context,
	queries *dbsqlc.Queries,
	testRun dbsqlc.TestRun,
	request *schema.CommitTestRunResult,
	submissionID uuid.UUID,
) (dbsqlc.TestRun, string, error) {
	resultID, err := queries.GetTestRunResultBySubmissionID(ctx, dbsqlc.GetTestRunResultBySubmissionIDParams{
		TestRunID:    testRun.ID,
		SubmissionID: uuid.NullUUID{UUID: submissionID, Valid: true},
	})
	if err == nil {
		return testRun, resultID.String(), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return dbsqlc.TestRun{}, "", fmt.Errorf("failed to find existing test run submission: %w", err)
	}

	if testRun.IsClosed.Valid && testRun.IsClosed.Bool {
		return dbsqlc.TestRun{}, "", ErrTestRunClosed
	}
	if testRun.TestPlanID.Valid {
		if err := ensureTestPlanNotLocked(ctx, queries, int64(testRun.TestPlanID.Int32)); err != nil {
			return dbsqlc.TestRun{}, "", err
		}
	}
	isDraft, err := queries.IsTestCaseActive(ctx, testRun.TestCaseID)
	if err != nil {
		return dbsqlc.TestRun{}, "", fmt.Errorf("failed to check whether the test case is active: %w", err)
	}
	if isDraft.Valid && isDraft.Bool {
		return dbsqlc.TestRun{}, "", ErrTestCaseDraft
	}
	siblings, err := queries.GetTestRunSiblingsForUpdate(ctx, dbsqlc.GetTestRunSiblingsForUpdateParams{
		TestCaseID: testRun.TestCaseID,
		TestPlanID: testRun.TestPlanID.Int32,
		TestRunID:  testRun.ID,
	})
	if err != nil {
		return dbsqlc.TestRun{}, "", fmt.Errorf("failed to lock sibling test runs: %w", err)
	}
	for _, sibling := range siblings {
		if sibling.IsClosed.Valid && sibling.IsClosed.Bool {
			return dbsqlc.TestRun{}, "", ErrTestCaseClosed
		}
	}

	_, err = queries.CommitTestRunResult(ctx, dbsqlc.CommitTestRunResultParams{
		ID:             testRun.ID,
		TestedByID:     common.NewNullInt32(int32(request.UserID)),
		Notes:          request.Notes,
		UpdatedAt:      common.NullTime(time.Now()),
		ResultState:    request.State,
		IsClosed:       common.NewNullBool(request.IsClosed),
		TestedOn:       request.TestedOn,
		ActualResult:   common.NullString(request.ActualResult),
		ExpectedResult: common.NullString(cmp.Or(request.ExpectedResult, testRun.ExpectedResult.String)),
		EnvironmentID:  common.NewNullInt32(request.EnvironmentID),
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return dbsqlc.TestRun{}, "", ErrTestRunClosed
		}
		return dbsqlc.TestRun{}, "", fmt.Errorf("failed to update test run: %w", err)
	}

	resultID, err = queries.InsertTestRunResult(ctx, dbsqlc.InsertTestRunResultParams{
		ID:        uuid.New(),
		TestRunID: testRun.ID,
		SubmissionID: uuid.NullUUID{
			UUID:  submissionID,
			Valid: true,
		},
		Status:     request.State,
		Result:     request.ActualResult,
		Notes:      common.NullString(request.Notes),
		ExecutedBy: common.NewNullInt32(int32(request.UserID)),
		ExecutedAt: request.TestedOn,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	})
	if err != nil {
		return dbsqlc.TestRun{}, "", fmt.Errorf("failed to insert to test_run_results: %w", err)
	}

	testRun, err = queries.GetTestRun(ctx, testRun.ID)
	if err != nil {
		return dbsqlc.TestRun{}, "", fmt.Errorf("failed to fetch updated test run: %w", err)
	}
	return testRun, resultID.String(), nil
}

// CommitBulk implements TestRunService.
func (t *testRunService) CommitBulk(ctx context.Context, bulkRequest *schema.BulkCommitTestResults) (bool, error) {
	runIDs := make([]uuid.UUID, 0, len(bulkRequest.TestResults))
	seenRunIDs := make(map[uuid.UUID]struct{}, len(bulkRequest.TestResults))
	for i := range bulkRequest.TestResults {
		request := &bulkRequest.TestResults[i]
		runID, err := uuid.Parse(request.TestRunID)
		if err != nil {
			return false, fmt.Errorf("invalid test run id %q: %w", request.TestRunID, err)
		}
		if _, exists := seenRunIDs[runID]; exists {
			return false, fmt.Errorf("%w: %q", ErrDuplicateTestRunInBulk, request.TestRunID)
		}
		seenRunIDs[runID] = struct{}{}
		runIDs = append(runIDs, runID)
		if _, err := parseCommitSubmissionID(request); err != nil {
			return false, err
		}
	}

	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	queries := dbsqlc.New(tx)
	sort.Slice(runIDs, func(i, j int) bool {
		return runIDs[i].String() < runIDs[j].String()
	})
	runs := make(map[uuid.UUID]dbsqlc.TestRun, len(runIDs))
	caseIDsByID := make(map[uuid.UUID]struct{}, len(runIDs))
	for _, runID := range runIDs {
		testRun, err := queries.GetTestRun(ctx, runID)
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		if err != nil {
			return false, fmt.Errorf("failed to fetch test run: %w", err)
		}
		caseIDsByID[testRun.TestCaseID] = struct{}{}
	}
	caseIDs := make([]uuid.UUID, 0, len(caseIDsByID))
	for caseID := range caseIDsByID {
		caseIDs = append(caseIDs, caseID)
	}
	sort.Slice(caseIDs, func(i, j int) bool {
		return caseIDs[i].String() < caseIDs[j].String()
	})
	for _, caseID := range caseIDs {
		if _, err := queries.LockTestCaseForUpdate(ctx, caseID); err != nil {
			return false, fmt.Errorf("failed to lock test case eligibility: %w", err)
		}
	}
	for _, runID := range runIDs {
		testRun, err := queries.GetTestRunForUpdate(ctx, runID)
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		if err != nil {
			return false, fmt.Errorf("failed to lock test run: %w", err)
		}
		runs[runID] = testRun
	}

	for i := range bulkRequest.TestResults {
		request := &bulkRequest.TestResults[i]
		request.UserID = bulkRequest.UserID
		runID, _ := uuid.Parse(request.TestRunID)
		submissionID, _ := uuid.Parse(request.SubmissionID)
		updatedRun, _, err := t.commitTestRunResult(ctx, queries, runs[runID], request, submissionID)
		if err != nil {
			return false, err
		}
		runs[runID] = updatedRun
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// ensureTestRunNotLocked returns ErrTestPlanLocked if the test run belongs to a locked test plan.
func (t *testRunService) ensureTestRunNotLocked(ctx context.Context, testRunID uuid.UUID) error {
	locked, err := t.queries.IsTestRunPlanLocked(ctx, testRunID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to check whether the test plan is locked: %w", err)
	}
	if locked {
		return ErrTestPlanLocked
	}
	return nil
}

// GetOneTestRun implements TestRunService
func (t *testRunService) GetOneTestRun(ctx context.Context, testRunID string) (*dbsqlc.TestRun, error) {
	testRun, err := t.queries.GetTestRun(ctx, uuid.MustParse(testRunID))
	if err != nil {
		return nil, fmt.Errorf("failed to get test run %s: %w", testRunID, err)
	}

	return &testRun, nil
}

// DeleteByID implements TestRunService.
func (t *testRunService) DeleteByID(ctx context.Context, testRunID string) error {
	runID, err := uuid.Parse(testRunID)
	if err != nil {
		return fmt.Errorf("invalid test run id: %w", err)
	}
	if err := t.ensureTestRunNotLocked(ctx, runID); err != nil {
		return err
	}
	_, err = t.queries.DeleteTestRun(ctx, runID)
	return err
}

// CreateFromFoundIssues implements TestRunService.
func (t *testRunService) CreateFromFoundIssues(ctx context.Context, request *schema.NewFoundIssuesRequest) {
	panic("unimplemented")
}

func (t *testRunService) Execute(ctx context.Context, request *schema.ExecuteTestRunRequest) (*dbsqlc.TestRun, string, error) {
	runUUID, err := uuid.Parse(request.ID)
	if err != nil {
		return nil, "", fmt.Errorf("invalid test run ID: %w", err)
	}
	if err := t.ensureTestRunNotLocked(ctx, runUUID); err != nil {
		return nil, "", err
	}

	sqlTx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer sqlTx.Rollback()

	tx := dbsqlc.New(sqlTx)

	err = tx.ExecuteTestRun(ctx, dbsqlc.ExecuteTestRunParams{
		ID:             runUUID,
		ResultState:    dbsqlc.TestRunState(request.Status),
		TestedByID:     common.NewNullInt32(int32(request.ExecutedBy)),
		Notes:          request.Notes,
		ActualResult:   common.NullString(request.Result),
		ExpectedResult: common.NullString(request.ExpectedResult),
		EnvironmentID:  common.NewNullInt32(request.EnvironmentID),
	})
	if err != nil {
		return nil, "", fmt.Errorf("failed to execute test case: %w", err)
	}

	// Insert itnot test_run_results for history
	insertedResultID, err := tx.InsertTestRunResult(ctx, dbsqlc.InsertTestRunResultParams{
		ID:         uuid.New(),
		TestRunID:  runUUID,
		Status:     dbsqlc.TestRunState(request.Status),
		Result:     request.Result,
		Notes:      common.NullString(request.Notes),
		ExecutedBy: common.NewNullInt32(int32(request.ExecutedBy)),
		ExecutedAt: time.Now(),
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	})
	if err != nil {
		return nil, "", fmt.Errorf("failed to insert test run result: %w", err)
	}

	tr, err := tx.GetTestRun(ctx, runUUID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to fetch updated test case: %w", err)
	}

	if err := sqlTx.Commit(); err != nil {
		return nil, "", err
	}

	return &tr, insertedResultID.String(), nil
}

func (t *testRunService) IsTestPlanActive(ctx context.Context, planID int64) (bool, error) {
	plan, err := t.queries.IsTestPlanActive(ctx, planID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !plan.IsComplete.Bool, nil
}

func (t *testRunService) IsTestCaseActive(ctx context.Context, caseID string) (bool, error) {
	isDraft, err := t.queries.IsTestCaseActive(ctx, uuid.MustParse(caseID))
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if isDraft.Valid && isDraft.Bool {
		return false, nil
	}
	return true, nil
}

func (t *testRunService) CheckTestCaseExecutionEligibility(ctx context.Context, caseID string, testPlanID int32) error {
	id, err := uuid.Parse(caseID)
	if err != nil {
		return fmt.Errorf("invalid test case id: %w", err)
	}
	isDraft, err := t.queries.IsTestCaseActive(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to check test case eligibility: %w", err)
	}
	if isDraft.Valid && isDraft.Bool {
		return ErrTestCaseDraft
	}
	hasClosedRun, err := t.queries.TestCaseHasClosedRun(ctx, dbsqlc.TestCaseHasClosedRunParams{
		TestCaseID: id,
		TestPlanID: testPlanID,
	})
	if err != nil {
		return fmt.Errorf("failed to check closed test runs: %w", err)
	}
	if hasClosedRun {
		return ErrTestCaseClosed
	}
	return nil
}

func (t *testRunService) CloseTestRun(ctx context.Context, testRunID string) (*dbsqlc.TestRun, error) {
	id := uuid.MustParse(testRunID)
	tr, err := t.queries.GetTestRun(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch test run: %w", err)
	}
	if tr.IsClosed.Valid && tr.IsClosed.Bool {
		return &tr, nil
	}
	err = t.queries.CloseTestRun(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to close test run: %w", err)
	}

	closedRun, err := t.queries.GetTestRun(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch closed test run: %w", err)
	}
	return &closedRun, nil
}

func (t *testRunService) SubscribeToLogs(runID string) (<-chan schema.RunnerMessage, error) {
	ch := make(chan schema.RunnerMessage, 100) // buffered channel to avoid blocking
	t.subscribers[runID] = append(t.subscribers[runID], ch)
	return ch, nil
}

func (t *testRunService) PublishLog(runID string, msg schema.RunnerMessage) error {
	subs, ok := t.subscribers[runID]
	if !ok {
		return nil
	}
	for _, ch := range subs {
		select {
		case ch <- msg:
		default:
			t.logger.Warn("subscriber channel full, skipping log message", "runID", runID)
		}
	}
	return nil
}

func (t *testRunService) SaveAttachment(ctx context.Context, resultID string, uploadedBy int64, file *schema.AttachmentRequest) (*schema.AttachmentResponse, error) {
	resultUUID, err := uuid.Parse(resultID)
	if err != nil {
		return nil, fmt.Errorf("invalid test run result ID: %w", err)
	}
	locked, err := t.queries.IsTestRunResultPlanLocked(ctx, resultUUID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("failed to check whether the test plan is locked: %w", err)
	}
	if locked {
		return nil, ErrTestPlanLocked
	}

	_, err = common.ValidateAttachment(file.FileName, file.ContentType, file.Size, t.maxFileSize)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid result ID", ErrNotFound)
	}

	// Use only the base name so a crafted file name cannot escape the storage directory,
	// and nest under the attachment ID so files with the same name don't overwrite each other.
	attachmentID := uuid.New()
	fileName := filepath.Base(file.FileName)
	storageDir := fmt.Sprintf("test-results/%s/%s", resultUUID, attachmentID)
	storageKey := path.Join(storageDir, fileName)
	storageURL := "/uploads/" + path.Join(storageDir, url.PathEscape(fileName))

	if err := t.storage.MkdirAll(storageDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create storage directory: %w", err)
	}

	f, err := t.storage.Create(storageKey)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if _, err := io.Copy(f, file.Content); err != nil {
		return nil, fmt.Errorf("failed to write attachment to storage: %w", err)
	}

	rows, err := t.queries.InsertTestRunAttachment(ctx, dbsqlc.InsertTestRunAttachmentParams{
		ID:              attachmentID,
		TestRunResultID: resultUUID,
		UploadedBy:      int32(uploadedBy),
		FileName:        fileName,
		FileType:        file.ContentType,
		FileSize:        file.Size,
		StorageKey:      storageKey,
		StorageUrl:      storageURL,
		CreatedAt:       time.Now(),
	})
	if err != nil || rows == 0 {
		_ = t.storage.Remove(storageKey)
		if err == nil {
			return nil, fmt.Errorf("%w: test run result %s", ErrNotFound, resultID)
		}
		return nil, fmt.Errorf("failed to save attachment metadata: %w", err)
	}

	return &schema.AttachmentResponse{
		ID:         attachmentID.String(),
		FileName:   fileName,
		FileType:   file.ContentType,
		FileSize:   file.Size,
		StorageUrl: storageURL,
	}, nil
}

func (t *testRunService) GetAttachments(ctx context.Context, resultID string) ([]schema.AttachmentResponse, error) {
	resultUUID, err := uuid.Parse(resultID)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid result ID", ErrNotFound)
	}

	rows, err := t.queries.ListTestRunAttachments(ctx, resultUUID)
	if err != nil {
		return nil, fmt.Errorf("failed to list attachments: %w", err)
	}

	attachments := make([]schema.AttachmentResponse, 0, len(rows))
	for _, row := range rows {
		attachments = append(attachments, schema.AttachmentResponse{
			ID:         row.ID.String(),
			FileName:   row.FileName,
			FileType:   row.FileType,
			FileSize:   row.FileSize,
			StorageUrl: row.StorageUrl,
		})
	}
	return attachments, nil
}
func (t *testRunService) FindFiltered(ctx context.Context, filter schema.TestRunFilter) ([]schema.TestRunListItem, error) {
	params := dbsqlc.ListProjectTestRunsParams{
		ProjectID:  int32(filter.ProjectID),
		TestPlanID: common.NewNullInt64(filter.TestPlanID),
		TestCaseID: common.NewNullUUID(filter.TestCaseID),
		ResultState: dbsqlc.NullTestRunState{
			TestRunState: dbsqlc.TestRunState(filter.ResultState),
			Valid:        filter.ResultState != "",
		},
		PageLimit:  int32(filter.Limit),
		PageOffset: int32(filter.Offset),
	}
	rows, err := t.queries.ListProjectTestRuns(ctx, params)
	if err != nil {
		return nil, err
	}
	runs := make([]schema.TestRunListItem, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, schema.TestRunListItem{
			ID:             row.ID.String(),
			ProjectID:      int64(row.ProjectID),
			TestPlanID:     int64(row.TestPlanID.Int32),
			TestCaseID:     row.TestCaseID.String(),
			TestCaseCode:   row.TestCaseCode,
			TestCaseTitle:  row.TestCaseTitle,
			TestedByID:     int64(row.TestedByID.Int32),
			TestedBy:       row.TestedBy,
			AssignedToID:   int64(row.AssignedToID.Int32),
			ResultState:    string(row.ResultState),
			IsClosed:       row.IsClosed.Bool,
			Notes:          row.Notes,
			ActualResult:   row.ActualResult.String,
			ExpectedResult: row.ExpectedResult.String,
			TestedOn:       row.TestedOn.Format(time.DateOnly),
			EnvironmentID:  int64(row.EnvironmentID.Int32),
			CreatedAt:      common.FormatNullTime(row.CreatedAt),
			UpdatedAt:      common.FormatNullTime(row.UpdatedAt),
		})
	}
	return runs, nil
}

func (t *testRunService) FindResults(ctx context.Context, testRunID string) ([]schema.TestRunResultItem, error) {
	id, err := uuid.Parse(testRunID)
	if err != nil {
		return nil, fmt.Errorf("invalid test run ID %q: %w", testRunID, err)
	}
	rows, err := t.queries.ListTestRunResults(ctx, id)
	if err != nil {
		return nil, err
	}
	results := make([]schema.TestRunResultItem, 0, len(rows))
	for _, row := range rows {
		results = append(results, schema.TestRunResultItem{
			ID:             row.ID.String(),
			Status:         string(row.Status),
			Result:         row.Result,
			Notes:          row.Notes.String,
			ExecutedByID:   int64(row.ExecutedBy.Int32),
			ExecutedByName: row.ExecutedByName,
			ExecutedAt:     row.ExecutedAt.Format(time.RFC3339),
		})
	}
	return results, nil
}

func (t *testRunService) CreateComment(ctx context.Context, testRunID string, authorID int64, content string) (*schema.TestRunComment, error) {
	id, err := uuid.Parse(testRunID)
	if err != nil {
		return nil, fmt.Errorf("invalid test run ID %q: %w", testRunID, err)
	}
	row, err := t.queries.CreateTestRunComment(ctx, dbsqlc.CreateTestRunCommentParams{
		TestRunID: id,
		AuthorID:  int32(authorID),
		Content:   content,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create test run comment: %w", err)
	}
	return &schema.TestRunComment{
		ID:        row.ID,
		TestRunID: id.String(),
		AuthorID:  authorID,
		Content:   content,
		CreatedAt: row.CreatedAt.Format(time.RFC3339),
	}, nil
}

func (t *testRunService) ListComments(ctx context.Context, testRunID string) ([]schema.TestRunComment, error) {
	id, err := uuid.Parse(testRunID)
	if err != nil {
		return nil, fmt.Errorf("invalid test run ID %q: %w", testRunID, err)
	}
	rows, err := t.queries.ListTestRunComments(ctx, id)
	if err != nil {
		return nil, err
	}
	comments := make([]schema.TestRunComment, 0, len(rows))
	for _, row := range rows {
		comments = append(comments, schema.TestRunComment{
			ID:         row.ID,
			TestRunID:  id.String(),
			AuthorID:   int64(row.AuthorID),
			AuthorName: row.AuthorName,
			Content:    row.Content,
			CreatedAt:  row.CreatedAt.Format(time.RFC3339),
		})
	}
	return comments, nil
}
