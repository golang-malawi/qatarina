package test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
)

// accessFixture holds the services for one access test.
type accessFixture struct {
	db       *sql.DB
	access   services.AccessService
	orgs     services.OrgService
	projects services.ProjectService
	testers  services.TesterService
}

func newAccessFixture(t *testing.T) *accessFixture {
	t.Helper()
	db := openTestDB()
	t.Cleanup(func() { db.Close() })
	queries := dbsqlc.New(db)
	logger := logging.NewForTest()
	access := services.NewAccessService(db, queries, logger)
	return &accessFixture{
		db:       db,
		access:   access,
		orgs:     services.NewOrgService(db, queries, logger),
		projects: services.NewProjectService(db, queries, logger, services.NewModuleService(queries, 5), access),
		testers:  services.NewTesterService(queries, logger),
	}
}

// newUser signs up a user. Their organizations are removed before the user.
func (f *accessFixture) newUser(t *testing.T) int64 {
	t.Helper()
	_, id := createTestUser(t, f.db, newAuthService(t, f.db), "Secret123!")
	t.Cleanup(func() {
		f.db.Exec(`DELETE FROM projects WHERE org_id IN (SELECT id FROM orgs WHERE created_by_id = $1)`, id)
		if _, err := f.db.Exec(`DELETE FROM orgs WHERE created_by_id = $1`, id); err != nil {
			t.Logf("cleanup: failed to delete orgs of user %d: %v", id, err)
		}
	})
	return id
}

func (f *accessFixture) newSuperAdmin(t *testing.T) int64 {
	t.Helper()
	id := f.newUser(t)
	if _, err := f.db.Exec(`UPDATE users SET is_super_admin = true WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// newOrg creates a team organization owned by ownerID.
func (f *accessFixture) newOrg(t *testing.T, ownerID int64) int64 {
	t.Helper()
	org, err := f.orgs.Create(context.Background(), schema.CreateOrgRequest{Name: fmt.Sprintf("Org %d", time.Now().UnixNano())}, ownerID)
	if err != nil {
		t.Fatalf("failed to create org: %v", err)
	}
	return int64(org.ID)
}

// newProject creates a project in orgID (0 for the creator's personal
// organization) through the project service.
func (f *accessFixture) newProject(t *testing.T, creatorID, orgID int64, public bool) int64 {
	t.Helper()
	project, err := f.projects.Create(context.Background(), &schema.NewProjectRequest{
		Name:           "Access test",
		Code:           fmt.Sprintf("A%d", time.Now().UnixNano()%1_000_000_000),
		Description:    "access control test",
		Version:        "1.0.0",
		ProjectOwnerID: creatorID,
		OrgID:          orgID,
		IsPublic:       &public,
	})
	if err != nil {
		t.Fatalf("failed to create project: %v", err)
	}
	t.Cleanup(func() { f.db.Exec(`DELETE FROM projects WHERE id = $1`, project.ID) })
	return int64(project.ID)
}

func (f *accessFixture) role(t *testing.T, orgID int64, key string) int64 {
	t.Helper()
	roles, err := f.orgs.ListRoles(context.Background(), orgID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		if r.Key == key {
			return int64(r.ID)
		}
	}
	t.Fatalf("org %d has no %s role", orgID, key)
	return 0
}

func (f *accessFixture) orgAccess(t *testing.T, userID, orgID int64) *services.OrgAccess {
	t.Helper()
	a, err := f.access.OrgAccess(context.Background(), userID, orgID)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *accessFixture) projectAccess(t *testing.T, userID, projectID int64) *services.ProjectAccess {
	t.Helper()
	a, err := f.access.ProjectAccess(context.Background(), userID, projectID)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *accessFixture) addMember(t *testing.T, ownerID, orgID, userID int64, roleKey string) {
	t.Helper()
	if err := f.orgs.AddMember(context.Background(), f.orgAccess(t, ownerID, orgID), userID, f.role(t, orgID, roleKey)); err != nil {
		t.Fatalf("failed to add %s: %v", roleKey, err)
	}
}

func isRuleError(err error) bool {
	var ruleErr *services.AccessRuleError
	return errors.As(err, &ruleErr)
}

func TestSuperAdminOrgListPreservesMembership(t *testing.T) {
	f := newAccessFixture(t)
	owner, superAdmin := f.newUser(t), f.newSuperAdmin(t)
	memberOrg := f.newOrg(t, owner)
	foreignOrg := f.newOrg(t, owner)
	f.addMember(t, owner, memberOrg, superAdmin, services.RoleKeyEditor)

	orgs, err := f.orgs.ListForUser(context.Background(), superAdmin)
	if err != nil {
		t.Fatal(err)
	}

	var memberOrgFound, foreignOrgFound bool
	for _, org := range orgs {
		switch org.ID {
		case int32(memberOrg):
			memberOrgFound = true
			if org.RoleID == 0 || org.RoleName != "Editor" {
				t.Fatalf("super admin's membership should be preserved, got role ID %d and name %q", org.RoleID, org.RoleName)
			}
		case int32(foreignOrg):
			foreignOrgFound = true
			if org.RoleID != 0 || org.RoleName != "" {
				t.Fatalf("non-member organization should have no membership, got role ID %d and name %q", org.RoleID, org.RoleName)
			}
		}
	}
	if !memberOrgFound || !foreignOrgFound {
		t.Fatalf("super admin should see both organizations: member=%v foreign=%v", memberOrgFound, foreignOrgFound)
	}
}

// The permissions the code checks must be the ones the database knows.
func TestPermissionCatalogMatchesDatabase(t *testing.T) {
	f := newAccessFixture(t)
	perms, err := f.access.ListPermissions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, p := range perms {
		keys = append(keys, p.Key)
	}
	for _, p := range services.AllPermissions {
		if !slices.Contains(keys, string(p)) {
			t.Errorf("%s is checked in code but missing from the permissions table", p)
		}
	}
	if len(keys) != len(services.AllPermissions) {
		t.Errorf("the permissions table has %d permissions, the code %d", len(keys), len(services.AllPermissions))
	}
}

func TestProjectGoesToPersonalOrg(t *testing.T) {
	f := newAccessFixture(t)
	owner := f.newUser(t)
	projectID := f.newProject(t, owner, 0, true)

	a := f.projectAccess(t, owner, projectID)
	if !a.IsPersonalOrg || a.OrgRole != "Owner" {
		t.Fatalf("the project should be in the creator's personal organization, owned by them: %+v", a)
	}
	for _, p := range services.AllPermissions {
		if !a.Has(p) {
			t.Errorf("the owner should have %s", p)
		}
	}
}

func TestPublicAndPrivateVisibility(t *testing.T) {
	f := newAccessFixture(t)
	owner, outsider := f.newUser(t), f.newUser(t)
	public := f.newProject(t, owner, 0, true)
	private := f.newProject(t, owner, 0, false)
	ctx := context.Background()

	if _, err := f.access.Authorize(ctx, outsider, public, services.PermProjectView); err != nil {
		t.Fatalf("anyone signed in should view a public project: %v", err)
	}
	if _, err := f.access.Authorize(ctx, outsider, public, services.PermTestCaseCreate); !errors.Is(err, services.ErrForbidden) {
		t.Fatalf("an outsider must not change a public project, got %v", err)
	}
	if _, err := f.access.Authorize(ctx, outsider, private, services.PermProjectView); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("a private project should look missing to an outsider, got %v", err)
	}
	visible, err := f.access.VisibleProjects(ctx, outsider)
	if err != nil {
		t.Fatal(err)
	}
	if !visible.Allows(public) || visible.Allows(private) {
		t.Fatal("an outsider should see only the public project")
	}
}

func TestTeamOrgRoles(t *testing.T) {
	f := newAccessFixture(t)
	owner, editor, viewer := f.newUser(t), f.newUser(t), f.newUser(t)
	orgID := f.newOrg(t, owner)
	f.addMember(t, owner, orgID, editor, services.RoleKeyEditor)
	f.addMember(t, owner, orgID, viewer, services.RoleKeyViewer)
	projectID := f.newProject(t, editor, orgID, false)

	e := f.projectAccess(t, editor, projectID)
	if !e.Has(services.PermTestCaseCreate) || !e.Has(services.PermTestRunExecute) {
		t.Errorf("an editor should create test cases and run tests")
	}
	if e.Has(services.PermTestCaseDelete) || e.Has(services.PermProjectDelete) || e.Has(services.PermProjectManageAccess) {
		t.Errorf("an editor must not delete or manage access")
	}
	v := f.projectAccess(t, viewer, projectID)
	if !v.CanView() || v.Has(services.PermTestCaseCreate) {
		t.Errorf("a viewer should only view the private project")
	}
	// A viewer can't create projects in the organization
	if _, err := f.projects.Create(context.Background(), &schema.NewProjectRequest{
		Name: "x", Code: "XYZ", Description: "x", Version: "1", ProjectOwnerID: viewer, OrgID: orgID,
	}); !errors.Is(err, services.ErrForbidden) {
		t.Errorf("a viewer must not create projects, got %v", err)
	}
}

// A personal organization works like a team one: its owner can add members,
// who then get their role on its projects.
func TestPersonalOrgWorksLikeATeam(t *testing.T) {
	f := newAccessFixture(t)
	owner, member := f.newUser(t), f.newUser(t)
	projectID := f.newProject(t, owner, 0, false)
	personal := f.projectAccess(t, owner, projectID).OrgID
	ctx := context.Background()

	f.addMember(t, owner, personal, member, services.RoleKeyEditor)
	a := f.projectAccess(t, member, projectID)
	if a.OrgRole != "Editor" || !a.Has(services.PermTestCaseCreate) {
		t.Fatalf("a member of a personal organization should work on its projects with their role, got %+v", a)
	}
	// The usual rules apply: the only owner can't leave, a member can
	if err := f.orgs.RemoveMember(ctx, f.orgAccess(t, owner, personal), owner, ""); !isRuleError(err) {
		t.Fatalf("the only owner must not leave, got %v", err)
	}
	if err := f.orgs.RemoveMember(ctx, f.orgAccess(t, member, personal), member, ""); err != nil {
		t.Fatalf("a member should be able to leave: %v", err)
	}
	// It is still where its user's projects go, so it can't be deleted
	if err := f.orgs.DeleteOrg(ctx, f.orgAccess(t, owner, personal)); !isRuleError(err) {
		t.Fatalf("a personal organization must not be deletable, got %v", err)
	}
}

func TestCustomRoles(t *testing.T) {
	f := newAccessFixture(t)
	owner, admin, lead := f.newUser(t), f.newUser(t), f.newUser(t)
	orgID := f.newOrg(t, owner)
	f.addMember(t, owner, orgID, admin, services.RoleKeyAdmin)
	projectID := f.newProject(t, owner, orgID, false)
	ctx := context.Background()
	ownerAccess := f.orgAccess(t, owner, orgID)

	role, err := f.orgs.CreateRole(ctx, ownerAccess, schema.SaveOrgRoleRequest{
		Name:        "QA lead",
		Permissions: []string{"project.view", "test_case.create", "test_case.update", "test_case.delete"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.orgs.AddMember(ctx, ownerAccess, lead, int64(role.ID)); err != nil {
		t.Fatal(err)
	}
	if !f.projectAccess(t, lead, projectID).Has(services.PermTestCaseDelete) {
		t.Fatal("the custom role should grant test_case.delete")
	}

	// Customizing the role changes what its members may do
	if err := f.orgs.UpdateRole(ctx, ownerAccess, int64(role.ID), schema.SaveOrgRoleRequest{
		Name: "QA lead", Permissions: []string{"project.view", "test_case.create", "test_case.update"},
	}); err != nil {
		t.Fatal(err)
	}
	if f.projectAccess(t, lead, projectID).Has(services.PermTestCaseDelete) {
		t.Fatal("removing a permission from the role should take it away")
	}

	// The predefined roles can be customized too
	editorRole := f.role(t, orgID, services.RoleKeyEditor)
	if err := f.orgs.UpdateRole(ctx, ownerAccess, editorRole, schema.SaveOrgRoleRequest{
		Name: "Editor", Permissions: []string{"project.view", "test_case.create", "test_case.delete"},
	}); err != nil {
		t.Fatalf("customizing a predefined role: %v", err)
	}

	if err := f.orgs.UpdateRole(ctx, ownerAccess, f.role(t, orgID, services.RoleKeyOwner), schema.SaveOrgRoleRequest{Name: "Owner"}); !isRuleError(err) {
		t.Errorf("the owner role must not be editable, got %v", err)
	}
	if err := f.orgs.DeleteRole(ctx, ownerAccess, editorRole); !isRuleError(err) {
		t.Errorf("a predefined role must not be deletable, got %v", err)
	}
	if err := f.orgs.DeleteRole(ctx, ownerAccess, int64(role.ID)); !isRuleError(err) {
		t.Errorf("a role still given to someone must not be deletable, got %v", err)
	}
	if _, err := f.orgs.CreateRole(ctx, ownerAccess, schema.SaveOrgRoleRequest{Name: "x", Permissions: []string{"nope"}}); !isRuleError(err) {
		t.Errorf("an unknown permission should be refused, got %v", err)
	}

	// Nobody can grant more than they have: admins lack org.delete and can't make owners
	adminAccess := f.orgAccess(t, admin, orgID)
	if _, err := f.orgs.CreateRole(ctx, adminAccess, schema.SaveOrgRoleRequest{Name: "Deleter", Permissions: []string{"org.delete"}}); !isRuleError(err) {
		t.Errorf("an admin must not grant org.delete, got %v", err)
	}
	if err := f.orgs.ChangeMemberRole(ctx, adminAccess, lead, f.role(t, orgID, services.RoleKeyOwner), ""); !isRuleError(err) {
		t.Errorf("an admin must not make owners, got %v", err)
	}
}

func TestOrgAlwaysKeepsAnOwner(t *testing.T) {
	f := newAccessFixture(t)
	owner, second := f.newUser(t), f.newUser(t)
	orgID := f.newOrg(t, owner)
	ctx := context.Background()

	if err := f.orgs.RemoveMember(ctx, f.orgAccess(t, owner, orgID), owner, ""); !isRuleError(err) {
		t.Fatalf("the last owner must not leave, got %v", err)
	}
	f.addMember(t, owner, orgID, second, services.RoleKeyOwner)
	if err := f.orgs.ChangeMemberRole(ctx, f.orgAccess(t, second, orgID), owner, f.role(t, orgID, services.RoleKeyEditor), ""); err != nil {
		t.Fatalf("with another owner, an owner can be demoted: %v", err)
	}
}

func TestCollaborators(t *testing.T) {
	f := newAccessFixture(t)
	owner, client := f.newUser(t), f.newUser(t)
	orgID := f.newOrg(t, owner)
	shared := f.newProject(t, owner, orgID, false)
	other := f.newProject(t, owner, orgID, false)
	ctx := context.Background()

	if err := f.access.AddCollaborator(ctx, f.projectAccess(t, owner, shared), client, f.role(t, orgID, services.RoleKeyViewer)); err != nil {
		t.Fatal(err)
	}
	if !f.projectAccess(t, client, shared).CanView() {
		t.Fatal("a collaborator should see the project they collaborate on")
	}
	if _, err := f.access.Authorize(ctx, client, other, services.PermProjectView); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("a collaborator must not see the organization's other private projects, got %v", err)
	}
	// Roles come from the project's own organization
	foreign := f.newOrg(t, owner)
	if err := f.access.ChangeCollaboratorRole(ctx, f.projectAccess(t, owner, shared), client, f.role(t, foreign, services.RoleKeyEditor), ""); !isRuleError(err) {
		t.Fatalf("a role of another organization should be refused, got %v", err)
	}
	// Collaborators may leave
	if err := f.access.RemoveCollaborator(ctx, f.projectAccess(t, client, shared), client, ""); err != nil {
		t.Fatalf("a collaborator should be able to leave: %v", err)
	}
	if f.projectAccess(t, client, shared).CanView() {
		t.Fatal("after leaving, the private project should be hidden")
	}
}

func TestTransferProject(t *testing.T) {
	f := newAccessFixture(t)
	owner, client, viewer := f.newUser(t), f.newUser(t), f.newUser(t)
	projectID := f.newProject(t, owner, 0, false)
	ctx := context.Background()
	personal := f.projectAccess(t, owner, projectID).OrgID
	if err := f.access.AddCollaborator(ctx, f.projectAccess(t, owner, projectID), client, f.role(t, personal, services.RoleKeyEditor)); err != nil {
		t.Fatal(err)
	}

	// Moving needs project.create in the new organization
	locked := f.newOrg(t, viewer)
	f.addMember(t, viewer, locked, owner, services.RoleKeyViewer)
	if err := f.access.TransferProject(ctx, f.projectAccess(t, owner, projectID), locked, ""); !isRuleError(err) {
		t.Fatalf("moving into an organization without project.create should be refused, got %v", err)
	}

	team := f.newOrg(t, owner)
	if err := f.access.TransferProject(ctx, f.projectAccess(t, owner, projectID), team, "team work"); err != nil {
		t.Fatal(err)
	}
	if got := f.projectAccess(t, owner, projectID).OrgID; got != team {
		t.Fatalf("the project should now be in org %d, got %d", team, got)
	}
	if f.projectAccess(t, client, projectID).IsCollaborator() {
		t.Fatal("collaborators hold the old organization's roles, so they should be removed")
	}
}

func TestTesterNeedsAccess(t *testing.T) {
	f := newAccessFixture(t)
	owner, user := f.newUser(t), f.newUser(t)
	orgID := f.newOrg(t, owner)
	projectID := f.newProject(t, owner, orgID, true)
	ctx := context.Background()

	if err := f.testers.Assign(ctx, projectID, user, "engineer"); !isRuleError(err) {
		t.Fatalf("someone without access must not become a tester, got %v", err)
	}
	f.addMember(t, owner, orgID, user, services.RoleKeyEditor)
	if err := f.testers.Assign(ctx, projectID, user, "engineer"); err != nil {
		t.Fatalf("a member should become a tester: %v", err)
	}
	if err := f.orgs.RemoveMember(ctx, f.orgAccess(t, user, orgID), user, ""); err != nil {
		t.Fatal(err)
	}
	testers, err := f.testers.FindByProjectID(ctx, projectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tester := range testers {
		if tester.UserID == user {
			t.Fatal("leaving the organization should end the tester assignment")
		}
	}
}

func TestAccessAuditIsAppendOnlyAndRecorded(t *testing.T) {
	f := newAccessFixture(t)
	owner, member := f.newUser(t), f.newUser(t)
	orgID := f.newOrg(t, owner)
	f.addMember(t, owner, orgID, member, services.RoleKeyViewer)

	entries, _, err := f.orgs.ListAudit(context.Background(), orgID, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Action != schema.AccessAuditMemberAdded || entries[0].TargetUserID != int32(member) {
		t.Fatalf("adding a member should be audited, got %+v", entries)
	}
	if _, err := f.db.Exec(`UPDATE access_audit SET reason = 'edited' WHERE org_id = $1`, orgID); err == nil {
		t.Fatal("updating the audit log should fail")
	}
	if _, err := f.db.Exec(`DELETE FROM access_audit WHERE org_id = $1`, orgID); err == nil {
		t.Fatal("deleting from the audit log should fail")
	}
}

func TestDeletingOwnAccount(t *testing.T) {
	f := newAccessFixture(t)
	ctx := context.Background()

	t.Run("blocked while a personal project has collaborators", func(t *testing.T) {
		owner, client := f.newUser(t), f.newUser(t)
		projectID := f.newProject(t, owner, 0, true)
		personal := f.projectAccess(t, owner, projectID).OrgID
		if err := f.access.AddCollaborator(ctx, f.projectAccess(t, owner, projectID), client, f.role(t, personal, services.RoleKeyViewer)); err != nil {
			t.Fatal(err)
		}
		if err := f.access.DeleteUser(ctx, owner, owner, nil); !isRuleError(err) {
			t.Fatalf("got %v, want a rule error", err)
		}
	})

	t.Run("blocked while the only owner of a personal organization with members", func(t *testing.T) {
		owner, member := f.newUser(t), f.newUser(t)
		projectID := f.newProject(t, owner, 0, true)
		personal := f.projectAccess(t, owner, projectID).OrgID
		f.addMember(t, owner, personal, member, services.RoleKeyEditor)
		if err := f.access.DeleteUser(ctx, owner, owner, nil); !isRuleError(err) {
			t.Fatalf("got %v, want a rule error", err)
		}
	})

	t.Run("blocked while the only owner of a team with members", func(t *testing.T) {
		owner, member := f.newUser(t), f.newUser(t)
		orgID := f.newOrg(t, owner)
		f.addMember(t, owner, orgID, member, services.RoleKeyEditor)
		if err := f.access.DeleteUser(ctx, owner, owner, nil); !isRuleError(err) {
			t.Fatalf("got %v, want a rule error", err)
		}
	})

	t.Run("blocked while the only owner and member of a team", func(t *testing.T) {
		owner := f.newUser(t)
		orgID := f.newOrg(t, owner)
		if err := f.access.DeleteUser(ctx, owner, owner, nil); !isRuleError(err) {
			t.Fatalf("got %v, want a rule error", err)
		}
		if !f.orgAccess(t, owner, orgID).IsOwner {
			t.Fatal("the failed deletion should leave the user as the team's owner")
		}
	})

	t.Run("allowed once the empty team is deleted", func(t *testing.T) {
		owner := f.newUser(t)
		orgID := f.newOrg(t, owner)
		if err := f.orgs.DeleteOrg(ctx, f.orgAccess(t, owner, orgID)); err != nil {
			t.Fatal(err)
		}
		if err := f.access.DeleteUser(ctx, owner, owner, nil); err != nil {
			t.Fatalf("with no team left, the user should be able to delete their account: %v", err)
		}
	})

	t.Run("a user with nothing to hand over can delete their account", func(t *testing.T) {
		owner := f.newUser(t)
		if err := f.access.DeleteUser(ctx, owner, owner, nil); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a sole personal project is kept inactive", func(t *testing.T) {
		owner := f.newUser(t)
		projectID := f.newProject(t, owner, 0, true)
		if err := f.access.DeleteUser(ctx, owner, owner, nil); err != nil {
			t.Fatal(err)
		}
		var isActive bool
		if err := f.db.QueryRow(`SELECT is_active FROM projects WHERE id = $1`, projectID).Scan(&isActive); err != nil {
			t.Fatal(err)
		}
		if isActive {
			t.Fatal("the kept project should be inactive")
		}
	})
}

func TestSuperAdminDeletingAnOwner(t *testing.T) {
	f := newAccessFixture(t)
	owner, member, superAdmin := f.newUser(t), f.newUser(t), f.newSuperAdmin(t)
	orgID := f.newOrg(t, owner)
	f.addMember(t, owner, orgID, member, services.RoleKeyEditor)
	personalProject := f.newProject(t, owner, 0, false)
	ctx := context.Background()

	if err := f.access.DeleteUser(ctx, superAdmin, owner, nil); !isRuleError(err) {
		t.Fatalf("a new owner must be chosen for a team with members, got %v", err)
	}
	if err := f.access.DeleteUser(ctx, superAdmin, owner, &schema.DeleteUserRequest{
		Orgs: []schema.OrgDeletionDecision{{OrgID: orgID, NewOwnerID: member}},
	}); err != nil {
		t.Fatal(err)
	}
	if !f.orgAccess(t, member, orgID).IsOwner {
		t.Fatal("the chosen member should own the team")
	}
	if f.orgAccess(t, owner, orgID).IsMember() {
		t.Fatal("the deleted user's membership should have ended")
	}
	if a := f.projectAccess(t, superAdmin, personalProject); a.OrgRole != "Owner" {
		t.Fatalf("the super admin should look after the personal projects, got role %q", a.OrgRole)
	}
}

func TestSuperAdminDeletingOwnerOfSharedPersonalOrg(t *testing.T) {
	f := newAccessFixture(t)
	owner, member, superAdmin := f.newUser(t), f.newUser(t), f.newSuperAdmin(t)
	projectID := f.newProject(t, owner, 0, false)
	personal := f.projectAccess(t, owner, projectID).OrgID
	f.addMember(t, owner, personal, member, services.RoleKeyEditor)
	ctx := context.Background()

	if err := f.access.DeleteUser(ctx, superAdmin, owner, nil); !isRuleError(err) {
		t.Fatalf("a new owner must be chosen for a personal organization with members, got %v", err)
	}
	if err := f.access.DeleteUser(ctx, superAdmin, owner, &schema.DeleteUserRequest{
		Orgs: []schema.OrgDeletionDecision{{OrgID: personal, NewOwnerID: member}},
	}); err != nil {
		t.Fatal(err)
	}
	if !f.orgAccess(t, member, personal).IsOwner {
		t.Fatal("the chosen member should own the organization")
	}
	if f.orgAccess(t, superAdmin, personal).IsMember() {
		t.Fatal("the super admin should not join when a member took over")
	}
}

func TestSuperAdminDeletingSoleOwnerOfEmptyTeam(t *testing.T) {
	f := newAccessFixture(t)
	owner, superAdmin := f.newUser(t), f.newSuperAdmin(t)
	orgID := f.newOrg(t, owner)

	if err := f.access.DeleteUser(context.Background(), superAdmin, owner, nil); err != nil {
		t.Fatalf("a super admin should be able to delete the owner of an empty team: %v", err)
	}
	if !f.orgAccess(t, superAdmin, orgID).IsOwner {
		t.Fatal("the super admin should take over the empty team")
	}
	if f.orgAccess(t, owner, orgID).IsMember() {
		t.Fatal("the deleted user's membership should have ended")
	}
}