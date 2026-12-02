package test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
)

// accessFixture holds the services and a fresh owner for one access test.
type accessFixture struct {
	db       *sql.DB
	access   services.AccessService
	projects services.ProjectService
	testers  services.TesterService
	ownerID  int64
}

func newAccessFixture(t *testing.T) *accessFixture {
	t.Helper()
	db := openTestDB()
	t.Cleanup(func() { db.Close() })
	queries := dbsqlc.New(db)
	logger := logging.NewForTest()
	access := services.NewAccessService(db, queries, logger)
	f := &accessFixture{
		db:       db,
		access:   access,
		projects: services.NewProjectService(db, queries, logger, services.NewModuleService(queries, 5), access),
		testers:  services.NewTesterService(queries, logger),
	}
	f.ownerID = f.newUser(t)
	return f
}

func (f *accessFixture) newUser(t *testing.T) int64 {
	t.Helper()
	_, id := createTestUser(t, f.db, newAuthService(t, f.db), "Secret123!")
	return id
}

// newProject creates a project owned by f.ownerID through the project service,
// and deletes it before its users are deleted.
func (f *accessFixture) newProject(t *testing.T, public bool) int64 {
	t.Helper()
	project, err := f.projects.Create(context.Background(), &schema.NewProjectRequest{
		Name:           "Access test",
		Code:           fmt.Sprintf("A%d", time.Now().UnixNano()%1_000_000_000),
		Description:    "project access control test",
		Version:        "1.0.0",
		ProjectOwnerID: f.ownerID,
		IsPublic:       &public,
	})
	if err != nil {
		t.Fatalf("failed to create project: %v", err)
	}
	t.Cleanup(func() {
		if _, err := f.db.Exec(`DELETE FROM projects WHERE id = $1`, project.ID); err != nil {
			t.Logf("cleanup: failed to delete project %d: %v", project.ID, err)
		}
	})
	return int64(project.ID)
}

func (f *accessFixture) accessFor(t *testing.T, userID, projectID int64) *services.ProjectAccess {
	t.Helper()
	access, err := f.access.ProjectAccess(context.Background(), userID, projectID)
	if err != nil {
		t.Fatalf("failed to load access: %v", err)
	}
	return access
}

func (f *accessFixture) auditActions(t *testing.T, projectID int64) []string {
	t.Helper()
	entries, _, err := f.access.ListAudit(context.Background(), projectID, 1, 100)
	if err != nil {
		t.Fatalf("failed to list audit: %v", err)
	}
	actions := make([]string, 0, len(entries))
	// Oldest first is easier to read in assertions
	for i := len(entries) - 1; i >= 0; i-- {
		actions = append(actions, entries[i].Action)
	}
	return actions
}

func isRuleError(err error) bool {
	var ruleErr *services.AccessRuleError
	return errors.As(err, &ruleErr)
}

func TestProjectCreatorBecomesOwnerAdmin(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)

	owner := f.accessFor(t, f.ownerID, projectID)
	if !owner.IsOwner() || owner.Role != schema.ProjectRoleAdmin || !owner.CanAdmin() {
		t.Fatalf("creator should be the owner and an admin, got %+v", owner)
	}
	if got := f.auditActions(t, projectID); len(got) != 1 || got[0] != schema.AccessAuditMemberAdded {
		t.Fatalf("creating a project should audit the owner being added, got %v", got)
	}
}

func TestPublicAndPrivateProjectVisibility(t *testing.T) {
	f := newAccessFixture(t)
	public := f.newProject(t, true)
	private := f.newProject(t, false)
	outsider := f.newUser(t)
	ctx := context.Background()

	// A public project is readable by anyone signed in, but not changeable
	if _, err := f.access.Authorize(ctx, outsider, public, services.PermissionView); err != nil {
		t.Fatalf("outsider should view a public project: %v", err)
	}
	if _, err := f.access.Authorize(ctx, outsider, public, services.PermissionEdit); !errors.Is(err, services.ErrForbidden) {
		t.Fatalf("outsider must not edit a public project, got %v", err)
	}
	// A private project looks like it doesn't exist
	if _, err := f.access.Authorize(ctx, outsider, private, services.PermissionView); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("private project should be not found for an outsider, got %v", err)
	}
	visible, err := f.access.VisibleProjects(ctx, outsider)
	if err != nil {
		t.Fatal(err)
	}
	if !visible.Allows(public) || visible.Allows(private) {
		t.Fatalf("outsider should see only the public project")
	}

	// A viewer of the private project sees it but still can't change it
	if err := f.access.AddMember(ctx, f.accessFor(t, f.ownerID, private), outsider, schema.ProjectRoleViewer); err != nil {
		t.Fatalf("failed to add viewer: %v", err)
	}
	if _, err := f.access.Authorize(ctx, outsider, private, services.PermissionView); err != nil {
		t.Fatalf("viewer should see the private project: %v", err)
	}
	if _, err := f.access.Authorize(ctx, outsider, private, services.PermissionEdit); !errors.Is(err, services.ErrForbidden) {
		t.Fatalf("viewer must not edit, got %v", err)
	}
}

func TestMemberRolesAndOwnerProtection(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)
	editor := f.newUser(t)
	admin := f.newUser(t)
	ctx := context.Background()
	ownerAccess := f.accessFor(t, f.ownerID, projectID)

	if err := f.access.AddMember(ctx, ownerAccess, editor, schema.ProjectRoleEditor); err != nil {
		t.Fatal(err)
	}
	if err := f.access.AddMember(ctx, ownerAccess, editor, schema.ProjectRoleViewer); !isRuleError(err) {
		t.Fatalf("adding an existing member should be refused, got %v", err)
	}
	if err := f.access.AddMember(ctx, ownerAccess, admin, schema.ProjectRoleAdmin); err != nil {
		t.Fatal(err)
	}

	// Editors can change content but not manage members
	editorAccess := f.accessFor(t, editor, projectID)
	if !editorAccess.CanEdit() || editorAccess.CanAdmin() {
		t.Fatalf("editor should edit but not admin: %+v", editorAccess)
	}
	if err := f.access.ChangeMemberRole(ctx, editorAccess, admin, schema.ProjectRoleViewer, ""); !errors.Is(err, services.ErrForbidden) {
		t.Fatalf("editor must not change roles, got %v", err)
	}

	// Another admin can't demote or remove the owner
	adminAccess := f.accessFor(t, admin, projectID)
	if err := f.access.ChangeMemberRole(ctx, adminAccess, f.ownerID, schema.ProjectRoleEditor, ""); !isRuleError(err) {
		t.Fatalf("demoting the owner should be refused, got %v", err)
	}
	if err := f.access.RemoveMember(ctx, adminAccess, f.ownerID, ""); !isRuleError(err) {
		t.Fatalf("removing the owner should be refused, got %v", err)
	}

	// Admins change roles; any member may leave
	if err := f.access.ChangeMemberRole(ctx, adminAccess, editor, schema.ProjectRoleViewer, "read only for now"); err != nil {
		t.Fatal(err)
	}
	if err := f.access.RemoveMember(ctx, f.accessFor(t, editor, projectID), editor, ""); err != nil {
		t.Fatalf("a member should be able to leave: %v", err)
	}
	if f.accessFor(t, editor, projectID).IsMember() {
		t.Fatal("the member who left should no longer be a member")
	}

	want := []string{
		schema.AccessAuditMemberAdded,   // owner, at creation
		schema.AccessAuditMemberAdded,   // editor
		schema.AccessAuditMemberAdded,   // admin
		schema.AccessAuditRoleChanged,   // editor -> viewer
		schema.AccessAuditMemberRemoved, // viewer left
	}
	if got := f.auditActions(t, projectID); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("audit log = %v, want %v", got, want)
	}
}

func TestTransferOwnership(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)
	editor := f.newUser(t)
	admin := f.newUser(t)
	ctx := context.Background()
	ownerAccess := f.accessFor(t, f.ownerID, projectID)

	if err := f.access.AddMember(ctx, ownerAccess, editor, schema.ProjectRoleEditor); err != nil {
		t.Fatal(err)
	}
	if err := f.access.AddMember(ctx, ownerAccess, admin, schema.ProjectRoleAdmin); err != nil {
		t.Fatal(err)
	}

	// Only an admin can become the owner, and only the owner can hand it over
	if err := f.access.TransferOwnership(ctx, ownerAccess, editor, ""); !isRuleError(err) {
		t.Fatalf("transferring to an editor should be refused, got %v", err)
	}
	if err := f.access.TransferOwnership(ctx, f.accessFor(t, admin, projectID), admin, ""); !errors.Is(err, services.ErrForbidden) {
		t.Fatalf("a non-owner admin must not transfer ownership, got %v", err)
	}
	if err := f.access.TransferOwnership(ctx, ownerAccess, admin, "handing over"); err != nil {
		t.Fatal(err)
	}

	newOwner := f.accessFor(t, admin, projectID)
	previous := f.accessFor(t, f.ownerID, projectID)
	if !newOwner.IsOwner() {
		t.Fatal("the admin should now own the project")
	}
	if previous.IsOwner() || previous.Role != schema.ProjectRoleAdmin {
		t.Fatalf("the previous owner should stay an admin, got %+v", previous)
	}
}

func TestVisibilityChangeIsAudited(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)
	outsider := f.newUser(t)
	ctx := context.Background()

	if err := f.access.SetVisibility(ctx, f.accessFor(t, f.ownerID, projectID), false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.access.Authorize(ctx, outsider, projectID, services.PermissionView); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("project should be hidden once private, got %v", err)
	}
	got := f.auditActions(t, projectID)
	if got[len(got)-1] != schema.AccessAuditVisibilityChanged {
		t.Fatalf("visibility change should be audited, got %v", got)
	}
}

func TestTesterMustBeMember(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)
	user := f.newUser(t)
	ctx := context.Background()

	if err := f.testers.Assign(ctx, projectID, user, "engineer"); !isRuleError(err) {
		t.Fatalf("a non-member must not become a tester, got %v", err)
	}
	if err := f.access.AddMember(ctx, f.accessFor(t, f.ownerID, projectID), user, schema.ProjectRoleEditor); err != nil {
		t.Fatal(err)
	}
	if err := f.testers.Assign(ctx, projectID, user, "engineer"); err != nil {
		t.Fatalf("a member should become a tester: %v", err)
	}

	// Leaving the project ends the tester assignment too
	if err := f.access.RemoveMember(ctx, f.accessFor(t, user, projectID), user, ""); err != nil {
		t.Fatal(err)
	}
	testers, err := f.testers.FindByProjectID(ctx, projectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tester := range testers {
		if tester.UserID == user {
			t.Fatal("a former member should no longer be listed as a tester")
		}
	}
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)

	if _, err := f.db.Exec(`UPDATE project_access_audit SET reason = 'edited' WHERE project_id = $1`, projectID); err == nil {
		t.Fatal("updating the audit log should fail")
	}
	if _, err := f.db.Exec(`DELETE FROM project_access_audit WHERE project_id = $1`, projectID); err == nil {
		t.Fatal("deleting from the audit log should fail")
	}
}

func TestDeletingOwnAccountWithSharedProjectIsBlocked(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)
	member := f.newUser(t)
	ctx := context.Background()

	if err := f.access.AddMember(ctx, f.accessFor(t, f.ownerID, projectID), member, schema.ProjectRoleEditor); err != nil {
		t.Fatal(err)
	}
	if err := f.access.DeleteUser(ctx, f.ownerID, f.ownerID, nil); !isRuleError(err) {
		t.Fatalf("owner of a shared project must transfer it first, got %v", err)
	}
}

func TestDeletingOwnAccountKeepsSoleProjectInactive(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)

	if err := f.access.DeleteUser(context.Background(), f.ownerID, f.ownerID, nil); err != nil {
		t.Fatal(err)
	}
	var isActive bool
	if err := f.db.QueryRow(`SELECT is_active FROM projects WHERE id = $1`, projectID).Scan(&isActive); err != nil {
		t.Fatal(err)
	}
	if isActive {
		t.Fatal("a kept project should be inactive")
	}
}

func TestSuperAdminDeletingOwnerMustChooseNewOwner(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)
	admin := f.newUser(t)
	superAdmin := f.newUser(t)
	ctx := context.Background()
	if _, err := f.db.Exec(`UPDATE users SET is_super_admin = true WHERE id = $1`, superAdmin); err != nil {
		t.Fatal(err)
	}
	if err := f.access.AddMember(ctx, f.accessFor(t, f.ownerID, projectID), admin, schema.ProjectRoleAdmin); err != nil {
		t.Fatal(err)
	}

	if err := f.access.DeleteUser(ctx, superAdmin, f.ownerID, nil); !isRuleError(err) {
		t.Fatalf("a new owner must be chosen when the project has another admin, got %v", err)
	}
	err := f.access.DeleteUser(ctx, superAdmin, f.ownerID, &schema.DeleteUserRequest{
		Projects: []schema.OwnedProjectDecision{{ProjectID: projectID, NewOwnerID: admin}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !f.accessFor(t, admin, projectID).IsOwner() {
		t.Fatal("the chosen admin should own the project")
	}
	if f.accessFor(t, f.ownerID, projectID).IsMember() {
		t.Fatal("the deleted user's membership should have ended")
	}
}

func TestSuperAdminBecomesTemporaryOwner(t *testing.T) {
	f := newAccessFixture(t)
	projectID := f.newProject(t, true)
	superAdmin := f.newUser(t)
	if _, err := f.db.Exec(`UPDATE users SET is_super_admin = true WHERE id = $1`, superAdmin); err != nil {
		t.Fatal(err)
	}

	if err := f.access.DeleteUser(context.Background(), superAdmin, f.ownerID, nil); err != nil {
		t.Fatal(err)
	}
	if !f.accessFor(t, superAdmin, projectID).IsOwner() {
		t.Fatal("with no other admin, the super admin should become the owner")
	}
}
