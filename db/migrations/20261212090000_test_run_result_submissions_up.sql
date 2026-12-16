-- +goose Up
ALTER TABLE test_run_results
ADD COLUMN submission_id UUID;

CREATE UNIQUE INDEX idx_test_run_results_submission
ON test_run_results (test_run_id, submission_id)
WHERE submission_id IS NOT NULL;

-- +goose Down
DROP INDEX idx_test_run_results_submission;

ALTER TABLE test_run_results
DROP COLUMN submission_id;
