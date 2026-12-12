package test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/google/uuid"
)

func TestInitTestCaseSequenceIgnoresOutOfRangeSuffixes(t *testing.T) {
	f := newFreezeFixture(t)
	ctx := context.Background()
	prefix := "seq" + uuid.NewString()[:8]
	queries := dbsqlc.New(f.db)

	t.Cleanup(func() {
		f.db.Exec(`DELETE FROM test_case_sequences WHERE project_id = $1 AND prefix = $2`, f.projectID, prefix)
		f.db.Exec(`DELETE FROM test_cases WHERE project_id = $1 AND code LIKE $2 || '%'`, f.projectID, prefix)
	})

	for _, suffix := range []string{
		"2147483647",
		"2147483648",
		"999999999999999999999999999999999999999999999999999999999999",
	} {
		id, err := uuid.NewV7()
		if err != nil {
			t.Fatalf("creating test case ID failed: %v", err)
		}
		if _, err := f.db.Exec(
			`INSERT INTO test_cases (id, kind, code, title, description, created_by_id, project_id, created_at, updated_at)
			 VALUES ($1, 'general', $2, 'Sequence range', 'sequence range fixture', $3, $4, NOW(), NOW())`,
			id, prefix+suffix, f.ownerID, f.projectID,
		); err != nil {
			t.Fatalf("inserting test case with suffix %q failed: %v", suffix, err)
		}
	}

	if err := queries.InitTestCaseSequence(ctx, dbsqlc.InitTestCaseSequenceParams{
		ProjectID: f.projectID,
		Prefix:    prefix,
	}); err != nil {
		t.Fatalf("initializing sequence with out-of-range suffixes failed: %v", err)
	}

	currentVal, err := queries.GetNextTestCaseSequence(ctx, dbsqlc.GetNextTestCaseSequenceParams{
		ProjectID: f.projectID,
		Prefix:    prefix,
	})
	if err != nil {
		t.Fatalf("getting next sequence value failed: %v", err)
	}
	if currentVal != int64(2147483649) {
		t.Errorf("next sequence value = %d, want 2147483649", currentVal)
	}

	if _, err := f.db.Exec(
		`UPDATE test_case_sequences SET current_val = $3 WHERE project_id = $1 AND prefix = $2`,
		f.projectID, prefix, int64(42),
	); err != nil {
		t.Fatalf("updating existing sequence failed: %v", err)
	}
	if err := queries.InitTestCaseSequence(ctx, dbsqlc.InitTestCaseSequenceParams{
		ProjectID: f.projectID,
		Prefix:    prefix,
	}); err != nil {
		t.Fatalf("reinitializing existing sequence failed: %v", err)
	}
	var persistedVal int64
	if err := f.db.QueryRow(
		`SELECT current_val FROM test_case_sequences WHERE project_id = $1 AND prefix = $2`,
		f.projectID, prefix,
	).Scan(&persistedVal); err != nil {
		t.Fatalf("reading existing sequence failed: %v", err)
	}
	if persistedVal != 42 {
		t.Errorf("existing sequence value = %d, want 42", persistedVal)
	}

	t.Run("allocates beyond occupied integer boundary codes", func(t *testing.T) {
		boundaryPrefix := prefix + "b"
		t.Cleanup(func() {
			f.db.Exec(`DELETE FROM test_case_sequences WHERE project_id = $1 AND prefix = $2`, f.projectID, boundaryPrefix)
			f.db.Exec(`DELETE FROM test_cases WHERE project_id = $1 AND code LIKE $2 || '%'`, f.projectID, boundaryPrefix)
		})
		for _, suffix := range []string{"2147483646", "2147483647"} {
			id, err := uuid.NewV7()
			if err != nil {
				t.Fatalf("creating boundary test case ID failed: %v", err)
			}
			if _, err := f.db.Exec(
				`INSERT INTO test_cases (id, kind, code, title, description, created_by_id, project_id, created_at, updated_at)
				 VALUES ($1, 'general', $2, 'Sequence boundary', 'sequence boundary fixture', $3, $4, NOW(), NOW())`,
				id, boundaryPrefix+suffix, f.ownerID, f.projectID,
			); err != nil {
				t.Fatalf("inserting boundary test case with suffix %s failed: %v", suffix, err)
			}
		}
		if err := queries.InitTestCaseSequence(ctx, dbsqlc.InitTestCaseSequenceParams{
			ProjectID: f.projectID,
			Prefix:    boundaryPrefix,
		}); err != nil {
			t.Fatalf("initializing boundary sequence failed: %v", err)
		}
		first, err := queries.GetNextTestCaseSequence(ctx, dbsqlc.GetNextTestCaseSequenceParams{
			ProjectID: f.projectID,
			Prefix:    boundaryPrefix,
		})
		if err != nil {
			t.Fatalf("allocating after boundary codes failed: %v", err)
		}
		if first != int64(2147483648) {
			t.Errorf("first sequence value = %d, want 2147483648", first)
		}
		second, err := queries.GetNextTestCaseSequence(ctx, dbsqlc.GetNextTestCaseSequenceParams{
			ProjectID: f.projectID,
			Prefix:    boundaryPrefix,
		})
		if err != nil {
			t.Fatalf("allocating again near the integer boundary failed: %v", err)
		}
		if second != int64(2147483649) {
			t.Errorf("second sequence value = %d, want 2147483649", second)
		}
	})
}

func TestConcurrentCodeEditAndSequenceAllocation(t *testing.T) {
	f := newFreezeFixture(t)
	ctx := context.Background()
	queries := dbsqlc.New(f.db)
	project, err := queries.GetProject(ctx, f.projectID)
	if err != nil {
		t.Fatalf("loading fixture project failed: %v", err)
	}
	prefix := strings.ToLower(project.Code)
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("creating test case ID failed: %v", err)
	}
	t.Cleanup(func() {
		f.db.Exec(`DELETE FROM test_case_sequences WHERE project_id = $1 AND prefix = $2`, f.projectID, prefix)
		f.db.Exec(`DELETE FROM test_cases WHERE id = $1`, id)
	})
	if _, err := f.db.Exec(
		`INSERT INTO test_cases (id, kind, code, title, description, created_by_id, project_id, created_at, updated_at)
		 VALUES ($1, 'general', 'manual-code-edit', 'Manual code edit', 'sequence trigger fixture', $2, $3, NOW(), NOW())`,
		id, f.ownerID, f.projectID,
	); err != nil {
		t.Fatalf("inserting test case to edit failed: %v", err)
	}

	editTx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("beginning code-edit transaction failed: %v", err)
	}
	defer editTx.Rollback()
	var lockedProjectID int32
	if err := editTx.QueryRowContext(ctx, `SELECT id FROM projects WHERE id = $1 FOR UPDATE`, f.projectID).Scan(&lockedProjectID); err != nil {
		t.Fatalf("locking project for code edit failed: %v", err)
	}

	type allocation struct {
		value int64
		err   error
	}
	started := make(chan struct{})
	done := make(chan allocation, 1)
	go func() {
		close(started)
		txSQL, err := f.db.BeginTx(ctx, nil)
		if err != nil {
			done <- allocation{err: err}
			return
		}
		defer txSQL.Rollback()
		tx := dbsqlc.New(txSQL)
		if err := tx.InitTestCaseSequence(ctx, dbsqlc.InitTestCaseSequenceParams{
			ProjectID: f.projectID,
			Prefix:    prefix,
		}); err != nil {
			done <- allocation{err: err}
			return
		}
		value, err := tx.GetNextTestCaseSequence(ctx, dbsqlc.GetNextTestCaseSequenceParams{
			ProjectID: f.projectID,
			Prefix:    prefix,
		})
		if err == nil {
			err = txSQL.Commit()
		}
		done <- allocation{value: value, err: err}
	}()
	<-started

	var result allocation
	completedBeforeEdit := false
	select {
	case result = <-done:
		completedBeforeEdit = true
	case <-time.After(100 * time.Millisecond):
	}

	if _, err := editTx.ExecContext(ctx, `UPDATE test_cases SET code = $2 WHERE id = $1`, id, strings.ToUpper(project.Code)+"001"); err != nil {
		t.Fatalf("updating test case code failed: %v", err)
	}
	if err := editTx.Commit(); err != nil {
		t.Fatalf("committing code edit failed: %v", err)
	}

	if completedBeforeEdit {
		t.Error("sequence allocation completed before the concurrent code edit committed")
	} else {
		select {
		case result = <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("sequence allocation did not finish after the code edit committed")
		}
	}
	if result.err != nil {
		t.Fatalf("allocating after concurrent code edit failed: %v", result.err)
	}
	if result.value != 2 {
		t.Errorf("next sequence value = %d, want 2", result.value)
	}
}
