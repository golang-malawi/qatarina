package test

import (
	"context"
	"testing"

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
	if currentVal != 1 {
		t.Errorf("next sequence value = %d, want 1", currentVal)
	}

	if _, err := f.db.Exec(
		`UPDATE test_case_sequences SET current_val = $3 WHERE project_id = $1 AND prefix = $2`,
		f.projectID, prefix, int32(42),
	); err != nil {
		t.Fatalf("updating existing sequence failed: %v", err)
	}
	if err := queries.InitTestCaseSequence(ctx, dbsqlc.InitTestCaseSequenceParams{
		ProjectID: f.projectID,
		Prefix:    prefix,
	}); err != nil {
		t.Fatalf("reinitializing existing sequence failed: %v", err)
	}
	var persistedVal int32
	if err := f.db.QueryRow(
		`SELECT current_val FROM test_case_sequences WHERE project_id = $1 AND prefix = $2`,
		f.projectID, prefix,
	).Scan(&persistedVal); err != nil {
		t.Fatalf("reading existing sequence failed: %v", err)
	}
	if persistedVal != 42 {
		t.Errorf("existing sequence value = %d, want 42", persistedVal)
	}

	t.Run("seed leaves room for increment", func(t *testing.T) {
		boundaryPrefix := prefix + "b"
		t.Cleanup(func() {
			f.db.Exec(`DELETE FROM test_case_sequences WHERE project_id = $1 AND prefix = $2`, f.projectID, boundaryPrefix)
			f.db.Exec(`DELETE FROM test_cases WHERE project_id = $1 AND code LIKE $2 || '%'`, f.projectID, boundaryPrefix)
		})
		id, err := uuid.NewV7()
		if err != nil {
			t.Fatalf("creating boundary test case ID failed: %v", err)
		}
		if _, err := f.db.Exec(
			`INSERT INTO test_cases (id, kind, code, title, description, created_by_id, project_id, created_at, updated_at)
			 VALUES ($1, 'general', $2, 'Sequence boundary', 'sequence boundary fixture', $3, $4, NOW(), NOW())`,
			id, boundaryPrefix+"2147483646", f.ownerID, f.projectID,
		); err != nil {
			t.Fatalf("inserting boundary test case failed: %v", err)
		}
		if err := queries.InitTestCaseSequence(ctx, dbsqlc.InitTestCaseSequenceParams{
			ProjectID: f.projectID,
			Prefix:    boundaryPrefix,
		}); err != nil {
			t.Fatalf("initializing boundary sequence failed: %v", err)
		}
		next, err := queries.GetNextTestCaseSequence(ctx, dbsqlc.GetNextTestCaseSequenceParams{
			ProjectID: f.projectID,
			Prefix:    boundaryPrefix,
		})
		if err != nil {
			t.Fatalf("incrementing boundary sequence failed: %v", err)
		}
		if next != int32(2147483647) {
			t.Errorf("boundary sequence value = %d, want 2147483647", next)
		}
	})
}
