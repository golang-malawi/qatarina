type RunState = { result_state?: string; is_closed?: boolean };

// A run still waiting for a result. Compared exactly, as the server does, so a
// run in another state (e.g. blocked) is not mistaken for one without a result.
export function isWaitingForResult(run: RunState) {
  return run.result_state === "pending";
}

// Awaiting review: a result was recorded but the plan owner has not closed the run yet
export function isAwaitingReview(run: RunState) {
  return !run.is_closed && !isWaitingForResult(run);
}

// The test runs that stop a test plan from closing, split the same way as
// openTestRunsError in internal/services/testplan.go: the ones still waiting for
// a result, and the ones with a result that were not closed
export function countOpenTestRuns(runs: RunState[]) {
  const awaitingReview = runs.filter(isAwaitingReview);
  return {
    waitingForResult: runs.filter(isWaitingForResult).length,
    awaitingReview: awaitingReview.length,
    // Of the ones awaiting review, the failed ones, named when closing them all at once
    failed: awaitingReview.filter((run) => run.result_state === "failed").length,
  };
}
