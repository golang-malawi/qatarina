-- +goose Up
ALTER TABLE test_runs DROP COLUMN notes;
ALTER TABLE test_run_results DROP COLUMN notes;

-- +goose Down
ALTER TABLE test_runs ADD COLUMN notes TEXT NOT NULL DEFAULT '';
ALTER TABLE test_runs ALTER COLUMN notes DROP DEFAULT;
ALTER TABLE test_run_results ADD COLUMN notes TEXT;
