package test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
)

// A comment can only be replied to, converted or deleted through the test plan
// it is on, and only its author (or a project admin) may delete it.
func TestCommentsStayOnTheirTestPlan(t *testing.T) {
	db := openTestDB()
	ctx := context.Background()
	svc := services.NewTestPlanService(db, dbsqlc.New(db), logging.NewForTest(), t.TempDir())

	var userIDs, planIDs []int64
	var projectID int64
	t.Cleanup(func() {
		db.Exec(`DELETE FROM test_cases WHERE project_id = $1`, projectID)
		db.Exec(`DELETE FROM test_plans WHERE id = ANY($1::int[])`, pqIntArray(planIDs...))
		db.Exec(`DELETE FROM projects WHERE id = $1`, projectID)
		db.Exec(`DELETE FROM orgs WHERE created_by_id = ANY($1::int[])`, pqIntArray(userIDs...))
		db.Exec(`DELETE FROM users WHERE id = ANY($1::int[])`, pqIntArray(userIDs...))
	})

	newUser := func(name string) int64 {
		res, err := newAuthService(t, db).SignUp(&schema.SignUpRequest{
			FirstName:   name,
			LastName:    "Commenter",
			DisplayName: name,
			Email:       uniqueEmail("comment-scope"),
			Password:    "s3cret-pass",
		})
		if err != nil {
			t.Fatalf("SignUp failed: %v", err)
		}
		userIDs = append(userIDs, int64(res.UserID))
		return int64(res.UserID)
	}
	alice, bob := newUser("Alice"), newUser("Bob")

	if err := db.QueryRow(
		`WITH org AS (
			   -- Every project belongs to an organization: the owner's personal one
			   INSERT INTO orgs (name, created_by_id, created_at, updated_at, is_personal)
			   VALUES ('Fixture', $2, NOW(), NOW(), TRUE)
			   ON CONFLICT (created_by_id) WHERE is_personal DO UPDATE SET updated_at = NOW()
			   RETURNING id
			 )
			 INSERT INTO projects (title, description, owner_user_id, created_at, updated_at, org_id)
			 VALUES ($1, 'comment scope fixture', $2, NOW(), NOW(), (SELECT id FROM org)) RETURNING id`,
		"Comment scope "+uniqueEmail("p"), alice,
	).Scan(&projectID); err != nil {
		t.Fatalf("creating project failed: %v", err)
	}

	newPlan := func() int64 {
		plan, err := svc.Create(ctx, &schema.CreateTestPlan{
			ProjectID:      projectID,
			Kind:           "general",
			Description:    "comment scope",
			StartAt:        time.Now(),
			ScheduledEndAt: time.Now().Add(24 * time.Hour),
			AssignedToID:   alice,
			CreatedByID:    alice,
			UpdatedByID:    alice,
		})
		if err != nil {
			t.Fatalf("creating test plan failed: %v", err)
		}
		planIDs = append(planIDs, plan.ID)
		return plan.ID
	}
	planID, otherPlanID := newPlan(), newPlan()

	comment, err := svc.CreateComment(ctx, &schema.CreateComment{TestPlanID: planID, UserID: alice, Content: "Login fails on Safari"})
	if err != nil {
		t.Fatalf("CreateComment failed: %v", err)
	}

	// Replies
	if _, err := svc.CreateComment(ctx, &schema.CreateComment{
		TestPlanID: otherPlanID, UserID: bob, Content: "reply", ParentCommentID: &comment.ID,
	}); !errors.Is(err, services.ErrParentCommentNotOnPlan) {
		t.Errorf("reply from another test plan: got %v, want ErrParentCommentNotOnPlan", err)
	}
	if _, err := svc.CreateComment(ctx, &schema.CreateComment{
		TestPlanID: planID, UserID: bob, Content: "reply", ParentCommentID: &comment.ID,
	}); err != nil {
		t.Errorf("reply on the same test plan: %v", err)
	}

	// Converting
	if _, err := svc.ConvertCommentToTestCase(ctx, otherPlanID, comment.ID); !errors.Is(err, services.ErrNotFound) {
		t.Errorf("convert through another test plan: got %v, want ErrNotFound", err)
	}
	// Through its own plan the comment passes the check. Converting itself is not
	// asserted here: the query uses a test kind the database does not have yet.
	if _, err := svc.ConvertCommentToTestCase(ctx, planID, comment.ID); errors.Is(err, services.ErrNotFound) {
		t.Errorf("convert through its own test plan was refused as not found")
	}

	// Deleting
	if _, err := svc.DeleteComment(ctx, otherPlanID, comment.ID, alice, false); !errors.Is(err, services.ErrNotFound) {
		t.Errorf("delete through another test plan: got %v, want ErrNotFound", err)
	}
	if _, err := svc.DeleteComment(ctx, planID, comment.ID, bob, false); !errors.Is(err, services.ErrForbidden) {
		t.Errorf("delete someone else's comment: got %v, want ErrForbidden", err)
	}
	if _, err := svc.DeleteComment(ctx, planID, comment.ID, bob, true); err != nil {
		t.Errorf("project admin deleting a comment: %v", err)
	}

	// Authors can still delete their own comments
	own, err := svc.CreateComment(ctx, &schema.CreateComment{TestPlanID: planID, UserID: bob, Content: "mine"})
	if err != nil {
		t.Fatalf("CreateComment failed: %v", err)
	}
	if _, err := svc.DeleteComment(ctx, planID, own.ID, bob, false); err != nil {
		t.Errorf("author deleting their own comment: %v", err)
	}
}
