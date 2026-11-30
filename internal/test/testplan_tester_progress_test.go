package test

import (
	"context"
	"testing"

	"github.com/golang-malawi/qatarina/internal/schema"
)

func (f freezeFixture) ownerProgress(t *testing.T, planID int64) schema.TesterProgress {
	t.Helper()
	progress, err := f.plans.TesterProgress(context.Background(), planID)
	if err != nil {
		t.Fatalf("tester progress: %v", err)
	}
	for _, p := range progress {
		if p.TesterID == f.ownerID {
			return p
		}
	}
	t.Fatalf("no progress for tester %d in %+v", f.ownerID, progress)
	return schema.TesterProgress{}
}

func TestTestPlans_TesterProgress(t *testing.T) {
	f, _ := newCloseFixture(t)

	first, second, third := f.newTestCase(t, ""), f.newTestCase(t, ""), f.newTestCase(t, "")
	plan, err := f.createPlan(first, second, third)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}

	// Assigned but never tested: every case is outstanding
	got := f.ownerProgress(t, plan.ID)
	want := schema.TesterProgress{TesterID: f.ownerID, TesterName: got.TesterName, AssignedCount: 3}
	if got != want {
		t.Fatalf("before any run: got %+v, want %+v", got, want)
	}

	// Recording the same case twice counts it once
	run1, err := f.createRun(plan.ID, first)
	if err != nil {
		t.Fatalf("create first run: %v", err)
	}
	if err := f.commitRun(run1.ID.String(), false); err != nil {
		t.Fatalf("commit first run: %v", err)
	}
	run2, err := f.createRun(plan.ID, first)
	if err != nil {
		t.Fatalf("create second run: %v", err)
	}
	if err := f.commitRun(run2.ID.String(), false); err != nil {
		t.Fatalf("commit second run: %v", err)
	}

	got = f.ownerProgress(t, plan.ID)
	want.TestedCount, want.AwaitingReview = 1, 1
	if got != want {
		t.Fatalf("after recording one case twice: got %+v, want %+v", got, want)
	}

	// The owner closing one of the recordings marks the case reviewed
	if err := f.commitRun(run2.ID.String(), true); err != nil {
		t.Fatalf("close run: %v", err)
	}

	got = f.ownerProgress(t, plan.ID)
	want.AwaitingReview, want.ReviewedCount = 0, 1
	if got != want {
		t.Fatalf("after closing a run: got %+v, want %+v", got, want)
	}
}

func TestTestPlans_AssignedTestersCountsTestersWhoHaveNotStarted(t *testing.T) {
	f, _ := newCloseFixture(t)

	plan, err := f.createPlan(f.newTestCase(t, ""), f.newTestCase(t, ""))
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}

	got, err := f.plans.GetOneTestPlan(context.Background(), plan.ID)
	if err != nil {
		t.Fatalf("get plan: %v", err)
	}
	if got.AssignedTesters != 1 {
		t.Fatalf("assigned testers before any run = %d, want 1", got.AssignedTesters)
	}
}

func TestTestPlans_TestedAssignmentsCountEachCaseOnce(t *testing.T) {
	f, _ := newCloseFixture(t)
	ctx := context.Background()

	first, second := f.newTestCase(t, ""), f.newTestCase(t, "")
	plan, err := f.createPlan(first, second)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}

	// Recording the same case three times is still one tested assignment
	for range 3 {
		run, err := f.createRun(plan.ID, first)
		if err != nil {
			t.Fatalf("create run: %v", err)
		}
		if err := f.commitRun(run.ID.String(), false); err != nil {
			t.Fatalf("commit run: %v", err)
		}
	}

	// A run without a result does not count either
	if _, err := f.createRun(plan.ID, second); err != nil {
		t.Fatalf("create pending run: %v", err)
	}

	got, err := f.plans.GetOneTestPlan(ctx, plan.ID)
	if err != nil {
		t.Fatalf("get plan: %v", err)
	}
	if got.Assignments != 2 || got.TestedAssignments != 1 {
		t.Fatalf("assignments = %d, tested = %d, want 2 and 1", got.Assignments, got.TestedAssignments)
	}
}

func TestTestPlans_PendingRunIsNotTested(t *testing.T) {
	f, _ := newCloseFixture(t)

	testCase := f.newTestCase(t, "")
	plan, err := f.createPlan(testCase)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	// A run without a result yet, as when recording a result fails after the run was created
	if _, err := f.createRun(plan.ID, testCase); err != nil {
		t.Fatalf("create run: %v", err)
	}

	got := f.ownerProgress(t, plan.ID)
	if got.TestedCount != 0 || got.AwaitingReview != 0 {
		t.Fatalf("with only a pending run: got %+v, want nothing tested", got)
	}
}

func TestTestPlans_TesterProgressLeavesOutCasesWithoutATester(t *testing.T) {
	f, _ := newCloseFixture(t)

	testCase := f.newTestCase(t, "")
	plan, err := f.createPlan(testCase)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	// 0 marks a test case in the plan that no tester is assigned to
	if _, err := f.db.Exec(
		`INSERT INTO test_plan_cases (test_plan_id, test_case_id, assigned_to_id) VALUES ($1, $2, 0)`,
		plan.ID, f.newTestCase(t, ""),
	); err != nil {
		t.Fatalf("add unassigned test case: %v", err)
	}

	progress, err := f.plans.TesterProgress(context.Background(), plan.ID)
	if err != nil {
		t.Fatalf("tester progress: %v", err)
	}
	if len(progress) != 1 || progress[0].TesterID != f.ownerID || progress[0].AssignedCount != 1 {
		t.Fatalf("got %+v, want only the owner with 1 assigned test case", progress)
	}
}

func TestTestPlans_ResultRecordedForATesterCountsForThem(t *testing.T) {
	// Created before the fixture, so it is removed after the plan and runs that refer to it
	_, testerID := createTestUser(t, openTestDB(), newAuthService(t, openTestDB()), "tester-pass")
	f, _ := newCloseFixture(t)
	ctx := context.Background()

	testCase := f.newTestCase(t, "")
	plan, err := f.createPlan(testCase)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	if _, err := f.db.Exec(
		`INSERT INTO test_plan_cases (test_plan_id, test_case_id, assigned_to_id) VALUES ($1, $2, $3)`,
		plan.ID, testCase, testerID,
	); err != nil {
		t.Fatalf("assign tester: %v", err)
	}

	// The owner records the tester's run on their behalf
	run, err := f.runs.Create(ctx, &schema.TestRunRequest{
		ProjectID:    f.projectID,
		TestPlanID:   int32(plan.ID),
		TestCaseID:   testCase,
		OwnerID:      int32(f.ownerID),
		TestedByID:   int32(f.ownerID),
		AssignedToID: int32(testerID),
		Code:         "CLOSE-RUN",
	})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
	if err := f.commitRun(run.ID.String(), false); err != nil {
		t.Fatalf("commit run: %v", err)
	}

	progress, err := f.plans.TesterProgress(ctx, plan.ID)
	if err != nil {
		t.Fatalf("tester progress: %v", err)
	}
	if len(progress) != 2 {
		t.Fatalf("got %+v, want the owner and the tester", progress)
	}
	for _, p := range progress {
		switch p.TesterID {
		case testerID:
			if p.TestedCount != 1 {
				t.Fatalf("tester: got %+v, want their test case tested", p)
			}
		case f.ownerID:
			// The owner recorded the run, so it counts for the owner's own assignment too
			if p.TestedCount != 1 {
				t.Fatalf("owner: got %+v, want their test case tested", p)
			}
		}
	}
}
