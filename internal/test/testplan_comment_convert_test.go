package test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/google/uuid"
)

// Converting a comment makes a general test case with the project's next
// code, so a project can have several converted comments.
func TestConvertCommentToTestCase(t *testing.T) {
	db := openTestDB()
	ctx := context.Background()
	svc := services.NewTestPlanService(db, dbsqlc.New(db), logging.NewForTest(), t.TempDir())

	var projectID, planID int64
	_, userID := createTestUser(t, db, newAuthService(t, db), "s3cret-pass")
	t.Cleanup(func() {
		db.Exec(`DELETE FROM test_cases WHERE project_id = $1`, projectID)
		db.Exec(`DELETE FROM test_plans WHERE id = $1`, planID)
		db.Exec(`DELETE FROM test_case_sequences WHERE project_id = $1`, projectID)
		db.Exec(`DELETE FROM projects WHERE id = $1`, projectID)
		db.Exec(`DELETE FROM orgs WHERE created_by_id = $1`, userID)
	})

	code := "CV" + uuid.NewString()[:6]
	if err := db.QueryRow(
		`WITH org AS (
		   INSERT INTO orgs (name, created_by_id, created_at, updated_at, is_personal)
		   VALUES ('Convert comments', $2, NOW(), NOW(), TRUE)
		   ON CONFLICT (created_by_id) WHERE is_personal DO UPDATE SET updated_at = NOW()
		   RETURNING id
		 )
		 INSERT INTO projects (title, code, description, owner_user_id, created_at, updated_at, org_id)
		 VALUES ('Convert comments', $1, 'comment conversion fixture', $2, NOW(), NOW(), (SELECT id FROM org))
		 RETURNING id`,
		code, userID,
	).Scan(&projectID); err != nil {
		t.Fatalf("creating project failed: %v", err)
	}
	plan, err := svc.Create(ctx, &schema.CreateTestPlan{
		ProjectID:      projectID,
		Kind:           "general",
		Description:    "comment conversion",
		StartAt:        time.Now(),
		ScheduledEndAt: time.Now().Add(24 * time.Hour),
		AssignedToID:   userID,
		CreatedByID:    userID,
		UpdatedByID:    userID,
	})
	if err != nil {
		t.Fatalf("creating test plan failed: %v", err)
	}
	planID = plan.ID

	existingID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("creating existing test case ID failed: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO test_cases (id, kind, code, title, description, created_by_id, project_id, created_at, updated_at)
		 VALUES ($1, 'general', $2, 'Existing case', 'pre-sequence fixture', $3, $4, NOW(), NOW())`,
		existingID, code+"001", userID, projectID,
	); err != nil {
		t.Fatalf("creating existing test case failed: %v", err)
	}

	convert := func(content string) dbsqlc.TestCase {
		t.Helper()
		comment, err := svc.CreateComment(ctx, &schema.CreateComment{TestPlanID: planID, UserID: userID, Content: content})
		if err != nil {
			t.Fatalf("CreateComment failed: %v", err)
		}
		id, err := svc.ConvertCommentToTestCase(ctx, planID, comment.ID)
		if err != nil {
			t.Fatalf("ConvertCommentToTestCase failed: %v", err)
		}
		var tc dbsqlc.TestCase
		if err := db.QueryRow(`SELECT kind, code, description, project_id FROM test_cases WHERE id = $1`, id).
			Scan(&tc.Kind, &tc.Code, &tc.Description, &tc.ProjectID); err != nil {
			t.Fatalf("loading the new test case failed: %v", err)
		}
		return tc
	}

	first := convert("Login fails on Safari")
	second := convert("Logout button is hidden on mobile")

	if first.Kind != dbsqlc.TestKindGeneral {
		t.Errorf("kind = %q, want general", first.Kind)
	}
	if first.Description != "Login fails on Safari" {
		t.Errorf("description = %q, want the comment", first.Description)
	}
	if int64(first.ProjectID.Int32) != projectID {
		t.Errorf("project = %d, want the test plan's project %d", first.ProjectID.Int32, projectID)
	}
	nextCode := strings.ToUpper(code) + "002"
	if first.Code != nextCode {
		t.Errorf("first code = %q, want next available code %q", first.Code, nextCode)
	}
	if first.Code == "" || first.Code == second.Code {
		t.Errorf("codes %q and %q should be set and differ", first.Code, second.Code)
	}

	if _, err := svc.ConvertCommentToTestCase(ctx, planID, uuid.NewString()); !errors.Is(err, services.ErrNotFound) {
		t.Errorf("converting a missing comment: got %v, want ErrNotFound", err)
	}

	// A comment can only be converted through the test plan it was written on
	otherPlan, err := svc.Create(ctx, &schema.CreateTestPlan{
		ProjectID:      projectID,
		Kind:           "general",
		Description:    "other plan",
		StartAt:        time.Now(),
		ScheduledEndAt: time.Now().Add(24 * time.Hour),
		AssignedToID:   userID,
		CreatedByID:    userID,
		UpdatedByID:    userID,
	})
	if err != nil {
		t.Fatalf("creating the second test plan failed: %v", err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM test_plans WHERE id = $1`, otherPlan.ID) })

	comment, err := svc.CreateComment(ctx, &schema.CreateComment{TestPlanID: planID, UserID: userID, Content: "belongs to the first plan"})
	if err != nil {
		t.Fatalf("CreateComment failed: %v", err)
	}
	if _, err := svc.ConvertCommentToTestCase(ctx, otherPlan.ID, comment.ID); !errors.Is(err, services.ErrNotFound) {
		t.Errorf("converting a comment through another plan: got %v, want ErrNotFound", err)
	}
}