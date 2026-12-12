package test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/google/uuid"
)

func commitRequest(f freezeFixture, runID string, submissionID uuid.UUID, result string) *schema.CommitTestRunResult {
	return &schema.CommitTestRunResult{
		UserID:       f.ownerID,
		TestRunID:    runID,
		SubmissionID: submissionID.String(),
		TestedOn:     time.Now(),
		ActualResult: result,
		State:        dbsqlc.TestRunStatePassed,
	}
}

func TestTestRunCommitSubmissionIsIdempotent(t *testing.T) {
	f := newFreezeFixture(t)
	ctx := context.Background()
	testCase := f.newTestCase(t, "")
	plan, err := f.createPlan(testCase)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	run, err := f.createRun(plan.ID, testCase)
	if err != nil {
		t.Fatalf("create test run: %v", err)
	}

	submissionID := uuid.New()
	firstRequest := commitRequest(f, run.ID.String(), submissionID, "first")
	_, firstResultID, err := f.runs.CommitWithResultID(ctx, firstRequest)
	if err != nil {
		t.Fatalf("commit first result: %v", err)
	}

	_, _, err = f.runs.CommitWithResultID(ctx, commitRequest(f, run.ID.String(), uuid.New(), "second"))
	if err != nil {
		t.Fatalf("commit distinct result: %v", err)
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	type commitResult struct {
		id  string
		err error
	}
	results := make(chan commitResult, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, resultID, err := f.runs.CommitWithResultID(ctx, commitRequest(
				f, run.ID.String(), submissionID, "first",
			))
			results <- commitResult{id: resultID, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	for result := range results {
		if result.err != nil {
			t.Fatalf("retry submission: %v", result.err)
		}
		if result.id != firstResultID {
			t.Errorf("retry result ID = %q, want original %q", result.id, firstResultID)
		}
	}

	var count int
	if err := f.db.QueryRow(
		`SELECT COUNT(*) FROM test_run_results WHERE test_run_id = $1 AND submission_id = $2`,
		run.ID, submissionID,
	).Scan(&count); err != nil {
		t.Fatalf("count submission history: %v", err)
	}
	if count != 1 {
		t.Errorf("history rows for submission = %d, want 1", count)
	}

	var actualResult sql.NullString
	if err := f.db.QueryRow(
		`SELECT actual_result FROM test_runs WHERE id = $1`, run.ID,
	).Scan(&actualResult); err != nil {
		t.Fatalf("read current run result: %v", err)
	}
	if actualResult.String != "second" {
		t.Errorf("current run result = %q, want the distinct later result", actualResult.String)
	}
}

func TestTestRunCommitRollsBackWhenHistoryInsertFails(t *testing.T) {
	f := newFreezeFixture(t)
	ctx := context.Background()
	testCase := f.newTestCase(t, "")
	plan, err := f.createPlan(testCase)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	run, err := f.createRun(plan.ID, testCase)
	if err != nil {
		t.Fatalf("create test run: %v", err)
	}

	name := "fail_history_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		_, _ = f.db.Exec(`DROP TRIGGER IF EXISTS ` + name + ` ON test_run_results`)
		_, _ = f.db.Exec(`DROP FUNCTION IF EXISTS ` + name + `()`)
	})
	if _, err := f.db.Exec(fmt.Sprintf(
		`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced history insert failure'; END; $$`,
		name,
	)); err != nil {
		t.Fatalf("create failing history function: %v", err)
	}
	if _, err := f.db.Exec(fmt.Sprintf(
		`CREATE TRIGGER %s BEFORE INSERT ON test_run_results FOR EACH ROW WHEN (NEW.test_run_id = '%s'::uuid) EXECUTE FUNCTION %s()`,
		name, run.ID, name,
	)); err != nil {
		t.Fatalf("create failing history trigger: %v", err)
	}

	_, _, err = f.runs.CommitWithResultID(ctx, commitRequest(f, run.ID.String(), uuid.New(), "not saved"))
	if err == nil {
		t.Fatal("commit succeeded despite history insert failure")
	}

	var state dbsqlc.TestRunState
	var actualResult sql.NullString
	if err := f.db.QueryRow(
		`SELECT result_state, actual_result FROM test_runs WHERE id = $1`, run.ID,
	).Scan(&state, &actualResult); err != nil {
		t.Fatalf("read run after failed commit: %v", err)
	}
	if state != dbsqlc.TestRunStatePending || actualResult.Valid {
		t.Errorf("run changed after failed history insert: state=%q result=%+v", state, actualResult)
	}

	var count int
	if err := f.db.QueryRow(
		`SELECT COUNT(*) FROM test_run_results WHERE test_run_id = $1`, run.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count history after failed commit: %v", err)
	}
	if count != 0 {
		t.Errorf("history rows after failed commit = %d, want 0", count)
	}
}

func TestTestRunCommitRechecksCaseEligibility(t *testing.T) {
	f := newFreezeFixture(t)
	ctx := context.Background()
	testCase := f.newTestCase(t, "")
	plan, err := f.createPlan(testCase)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	target, err := f.createRun(plan.ID, testCase)
	if err != nil {
		t.Fatalf("create target run: %v", err)
	}

	if _, err := f.db.Exec(`UPDATE test_cases SET is_draft = TRUE WHERE id = $1`, testCase); err != nil {
		t.Fatalf("mark case as draft: %v", err)
	}
	_, _, err = f.runs.CommitWithResultID(ctx, commitRequest(f, target.ID.String(), uuid.New(), "draft"))
	if !errors.Is(err, services.ErrTestCaseDraft) {
		t.Fatalf("commit draft case: err = %v, want ErrTestCaseDraft", err)
	}
	if _, err := f.db.Exec(`UPDATE test_cases SET is_draft = FALSE WHERE id = $1`, testCase); err != nil {
		t.Fatalf("publish case: %v", err)
	}

	sibling, err := f.createRun(plan.ID, testCase)
	if err != nil {
		t.Fatalf("create sibling run: %v", err)
	}
	if _, err := f.runs.CloseTestRun(ctx, sibling.ID.String()); err != nil {
		t.Fatalf("close sibling run: %v", err)
	}
	_, _, err = f.runs.CommitWithResultID(ctx, commitRequest(f, target.ID.String(), uuid.New(), "closed case"))
	if !errors.Is(err, services.ErrTestCaseClosed) {
		t.Fatalf("commit case closed by sibling: err = %v, want ErrTestCaseClosed", err)
	}
}

func TestCommitBulkIsAtomicAndRejectsDuplicateRuns(t *testing.T) {
	f := newFreezeFixture(t)
	ctx := context.Background()
	firstCase := f.newTestCase(t, "")
	secondCase := f.newTestCase(t, "")
	plan, err := f.createPlan(firstCase, secondCase)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	firstRun, err := f.createRun(plan.ID, firstCase)
	if err != nil {
		t.Fatalf("create first run: %v", err)
	}
	secondRun, err := f.createRun(plan.ID, secondCase)
	if err != nil {
		t.Fatalf("create second run: %v", err)
	}

	duplicate := &schema.BulkCommitTestResults{UserID: f.ownerID, TestResults: []schema.CommitTestRunResult{
		*commitRequest(f, firstRun.ID.String(), uuid.New(), "first"),
		*commitRequest(f, firstRun.ID.String(), uuid.New(), "duplicate"),
	}}
	if _, err := f.runs.CommitBulk(ctx, duplicate); !errors.Is(err, services.ErrDuplicateTestRunInBulk) {
		t.Fatalf("bulk with duplicate run: err = %v, want ErrDuplicateTestRunInBulk", err)
	}

	if _, err := f.runs.CloseTestRun(ctx, secondRun.ID.String()); err != nil {
		t.Fatalf("close second run: %v", err)
	}
	batch := &schema.BulkCommitTestResults{UserID: f.ownerID, TestResults: []schema.CommitTestRunResult{
		*commitRequest(f, firstRun.ID.String(), uuid.New(), "first"),
		*commitRequest(f, secondRun.ID.String(), uuid.New(), "second"),
	}}
	if _, err := f.runs.CommitBulk(ctx, batch); !errors.Is(err, services.ErrTestRunClosed) {
		t.Fatalf("bulk with a closed run: err = %v, want ErrTestRunClosed", err)
	}

	var count int
	if err := f.db.QueryRow(
		`SELECT COUNT(*) FROM test_run_results WHERE test_run_id = $1`, firstRun.ID,
	).Scan(&count); err != nil {
		t.Fatalf("count first run history: %v", err)
	}
	if count != 0 {
		t.Errorf("first run history after rejected batch = %d, want 0", count)
	}
}
