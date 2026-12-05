package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/google/uuid"
)

// AccessRuleError is a request the caller may make but that breaks one of the
// access rules, e.g. removing an organization's last owner. Handlers report
// it as a conflict with its message.
type AccessRuleError struct {
	Message string
}

func (e *AccessRuleError) Error() string { return e.Message }

func ruleError(format string, args ...any) error {
	return &AccessRuleError{Message: fmt.Sprintf(format, args...)}
}

// grantedPermissions is what a user may do: either everything (owners and
// super admins) or a set of permissions.
type grantedPermissions struct {
	all   bool
	perms map[Permission]bool
}

func (g grantedPermissions) has(p Permission) bool {
	return g.all || g.perms[p]
}

func (g grantedPermissions) list() []string {
	if g.all {
		return permissionStrings(AllPermissions)
	}
	out := make([]string, 0, len(g.perms))
	for _, p := range AllPermissions {
		if g.perms[p] {
			out = append(out, string(p))
		}
	}
	return out
}

// ProjectAccess is what one user may do on one project. It comes from their
// role in the project's organization and their role as a collaborator on the
// project, whichever grants more.
type ProjectAccess struct {
	ProjectID     int64
	OrgID         int64
	OrgName       string
	UserID        int64
	IsPersonalOrg bool
	IsPublic      bool
	IsActive      bool
	IsSuperAdmin  bool
	// The user's role in the project's organization; empty when not a member
	OrgRole string
	// The user's role as a collaborator on the project; empty when not one
	CollaboratorRole string
	granted          grantedPermissions
}

func (a *ProjectAccess) IsOrgMember() bool    { return a.OrgRole != "" }
func (a *ProjectAccess) IsCollaborator() bool { return a.CollaboratorRole != "" }

// CanView reports whether the user can see the project at all. Anyone signed
// in can see a public project.
func (a *ProjectAccess) CanView() bool {
	return a.IsPublic || a.granted.has(PermProjectView)
}

func (a *ProjectAccess) Has(p Permission) bool {
	if p == PermProjectView {
		return a.CanView()
	}
	return a.granted.has(p)
}

func (a *ProjectAccess) Response() schema.ProjectAccessResponse {
	perms := a.granted.list()
	if a.CanView() && !slices.Contains(perms, string(PermProjectView)) {
		perms = append([]string{string(PermProjectView)}, perms...)
	}
	return schema.ProjectAccessResponse{
		ProjectID:        int32(a.ProjectID),
		OrgID:            int32(a.OrgID),
		OrgName:          a.OrgName,
		IsPersonalOrg:    a.IsPersonalOrg,
		IsPublic:         a.IsPublic,
		IsSuperAdmin:     a.IsSuperAdmin,
		OrgRole:          a.OrgRole,
		CollaboratorRole: a.CollaboratorRole,
		CanView:          a.CanView(),
		Permissions:      perms,
	}
}

// OrgAccess is what one user may do in one organization.
type OrgAccess struct {
	OrgID        int64
	UserID       int64
	Name         string
	IsPersonal   bool
	IsSuperAdmin bool
	// The user's role; empty when they are not a member
	Role    string
	IsOwner bool
	granted grantedPermissions
}

func (a *OrgAccess) IsMember() bool { return a.Role != "" }

// CanSee reports whether the user can see the organization: members and super admins.
func (a *OrgAccess) CanSee() bool { return a.IsSuperAdmin || a.IsMember() }

func (a *OrgAccess) Has(p Permission) bool { return a.granted.has(p) }

// ManagesOwners reports whether the user may make people owners or change
// owners' roles, which only owners and super admins may.
func (a *OrgAccess) ManagesOwners() bool { return a.IsOwner || a.IsSuperAdmin }

func (a *OrgAccess) Response() schema.OrgAccessResponse {
	return schema.OrgAccessResponse{
		OrgID:        int32(a.OrgID),
		IsPersonal:   a.IsPersonal,
		IsMember:     a.IsMember(),
		IsOwner:      a.IsOwner,
		IsSuperAdmin: a.IsSuperAdmin,
		Role:         a.Role,
		Permissions:  a.granted.list(),
	}
}

// ProjectFilter is the set of projects a user can see.
type ProjectFilter struct {
	// All is set for super admins, who can see every project
	All bool
	IDs map[int64]struct{}
}

func (f ProjectFilter) Allows(projectID int64) bool {
	if f.All {
		return true
	}
	_, ok := f.IDs[projectID]
	return ok
}

// IDList returns the visible project IDs, for SQL filters. It is only
// meaningful when All is false.
func (f ProjectFilter) IDList() []int32 {
	ids := make([]int32, 0, len(f.IDs))
	for id := range f.IDs {
		ids = append(ids, int32(id))
	}
	return ids
}

// ResourceKind names something that belongs to a project.
type ResourceKind string

const (
	ResourceProject       ResourceKind = "project"
	ResourceTestCase      ResourceKind = "test case"
	ResourceTestPlan      ResourceKind = "test plan"
	ResourceTestRun       ResourceKind = "test run"
	ResourceTestRunResult ResourceKind = "test run result"
	ResourceModule        ResourceKind = "module"
	ResourcePage          ResourceKind = "page"
	ResourceEnvironment   ResourceKind = "environment"
	ResourceReport        ResourceKind = "report"
	ResourceDocument      ResourceKind = "document"
)

type AccessService interface {
	// ProjectAccess loads what a user may do on a project. It returns
	// ErrNotFound when the project doesn't exist.
	ProjectAccess(ctx context.Context, userID, projectID int64) (*ProjectAccess, error)
	// Authorize checks that a user has a permission on a project. It returns
	// ErrNotFound when the project doesn't exist or the user can't see it, so
	// private projects aren't revealed, and ErrForbidden when they can see it
	// but may not do this.
	Authorize(ctx context.Context, userID, projectID int64, perm Permission) (*ProjectAccess, error)
	// OrgAccess loads what a user may do in an organization. It returns
	// ErrNotFound when the organization doesn't exist.
	OrgAccess(ctx context.Context, userID, orgID int64) (*OrgAccess, error)
	// AuthorizeOrg checks that a user has a permission in an organization,
	// answering ErrNotFound to non-members and ErrForbidden to members without it.
	AuthorizeOrg(ctx context.Context, userID, orgID int64, perm Permission) (*OrgAccess, error)
	// VisibleProjects returns the projects a user can see.
	VisibleProjects(ctx context.Context, userID int64) (ProjectFilter, error)
	// ResolveProjectID finds the project that something belongs to. It returns
	// ErrNotFound when it doesn't exist.
	ResolveProjectID(ctx context.Context, kind ResourceKind, id string) (int64, error)
	// HasProjectAccessGrant reports whether a user is a member of a project's
	// organization or a collaborator on it.
	HasProjectAccessGrant(ctx context.Context, projectID, userID int64) (bool, error)
	// EnsurePersonalOrg returns a user's personal organization, creating it if needed.
	EnsurePersonalOrg(ctx context.Context, userID int64) (int64, error)
	ListPermissions(ctx context.Context) ([]schema.PermissionInfo, error)

	ListCollaborators(ctx context.Context, projectID int64) ([]schema.ProjectCollaborator, error)
	AddCollaborator(ctx context.Context, actor *ProjectAccess, userID, roleID int64) error
	ChangeCollaboratorRole(ctx context.Context, actor *ProjectAccess, userID, roleID int64, reason string) error
	RemoveCollaborator(ctx context.Context, actor *ProjectAccess, userID int64, reason string) error
	SetVisibility(ctx context.Context, actor *ProjectAccess, isPublic bool, reason string) error
	// TransferProject moves a project to another organization. Its
	// collaborators are removed, since roles belong to the organization.
	TransferProject(ctx context.Context, actor *ProjectAccess, orgID int64, reason string) error
	ListProjectAudit(ctx context.Context, projectID int64, page, pageSize int) ([]schema.AccessAuditEntry, int64, error)

	// AccountDeletionCheck lists what must be settled before a user's account is deleted.
	AccountDeletionCheck(ctx context.Context, userID int64) (*schema.AccountDeletionCheck, error)
	// DeleteUser deactivates an account, first settling the organizations and
	// projects it owns and ending its memberships and collaborations.
	DeleteUser(ctx context.Context, actorID, userID int64, request *schema.DeleteUserRequest) error
}

type accessServiceImpl struct {
	db      *sql.DB
	queries *dbsqlc.Queries
	logger  logging.Logger
}

func NewAccessService(db *sql.DB, queries *dbsqlc.Queries, logger logging.Logger) AccessService {
	return &accessServiceImpl{db: db, queries: queries, logger: logger}
}

const accessModule = "access-service"

func (s *accessServiceImpl) isSuperAdmin(ctx context.Context, userID int64) (bool, error) {
	isSuperAdmin, err := s.queries.IsUserSuperAdmin(ctx, int32(userID))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("failed to load user: %w", err)
	}
	return isSuperAdmin, nil
}

// grantsOf loads the permissions of a set of roles. An owner role, or a
// super admin, grants everything.
func grantsOf(ctx context.Context, q *dbsqlc.Queries, all bool, roleIDs ...int32) (grantedPermissions, error) {
	if all {
		return grantedPermissions{all: true}, nil
	}
	ids := make([]int32, 0, len(roleIDs))
	for _, id := range roleIDs {
		if id != 0 {
			ids = append(ids, id)
		}
	}
	g := grantedPermissions{perms: map[Permission]bool{}}
	if len(ids) == 0 {
		return g, nil
	}
	perms, err := q.ListRolePermissions(ctx, ids)
	if err != nil {
		return g, fmt.Errorf("failed to load role permissions: %w", err)
	}
	for _, p := range perms {
		g.perms[Permission(p)] = true
	}
	return g, nil
}

func (s *accessServiceImpl) ProjectAccess(ctx context.Context, userID, projectID int64) (*ProjectAccess, error) {
	row, err := s.queries.GetProjectAccess(ctx, dbsqlc.GetProjectAccessParams{
		UserID:    int32(userID),
		ProjectID: int32(projectID),
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to load project access: %w", err)
	}
	isSuperAdmin, err := s.isSuperAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}
	granted, err := grantsOf(ctx, s.queries, isSuperAdmin || row.MemberIsOwner || row.CollaboratorIsOwner,
		row.MemberRoleID, row.CollaboratorRoleID)
	if err != nil {
		return nil, err
	}
	return &ProjectAccess{
		ProjectID:        int64(row.ProjectID),
		OrgID:            int64(row.OrgID),
		OrgName:          row.OrgName,
		UserID:           userID,
		IsPersonalOrg:    row.IsPersonal,
		IsPublic:         row.IsPublic,
		IsActive:         row.IsActive,
		IsSuperAdmin:     isSuperAdmin,
		OrgRole:          row.MemberRoleName,
		CollaboratorRole: row.CollaboratorRoleName,
		granted:          granted,
	}, nil
}

func (s *accessServiceImpl) Authorize(ctx context.Context, userID, projectID int64, perm Permission) (*ProjectAccess, error) {
	access, err := s.ProjectAccess(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	if !access.CanView() {
		return nil, ErrNotFound
	}
	if !access.Has(perm) {
		return access, ErrForbidden
	}
	return access, nil
}

func (s *accessServiceImpl) OrgAccess(ctx context.Context, userID, orgID int64) (*OrgAccess, error) {
	return loadOrgAccess(ctx, s.queries, userID, orgID)
}

func loadOrgAccess(ctx context.Context, q *dbsqlc.Queries, userID, orgID int64) (*OrgAccess, error) {
	row, err := q.GetOrgAccess(ctx, dbsqlc.GetOrgAccessParams{UserID: int32(userID), OrgID: int32(orgID)})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to load organization access: %w", err)
	}
	isSuperAdmin, err := q.IsUserSuperAdmin(ctx, int32(userID))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	granted, err := grantsOf(ctx, q, isSuperAdmin || row.IsOwner, row.RoleID)
	if err != nil {
		return nil, err
	}
	return &OrgAccess{
		OrgID:        int64(row.OrgID),
		UserID:       userID,
		Name:         row.Name,
		IsPersonal:   row.IsPersonal,
		IsSuperAdmin: isSuperAdmin,
		Role:         row.RoleName,
		IsOwner:      row.IsOwner,
		granted:      granted,
	}, nil
}

func (s *accessServiceImpl) AuthorizeOrg(ctx context.Context, userID, orgID int64, perm Permission) (*OrgAccess, error) {
	access, err := s.OrgAccess(ctx, userID, orgID)
	if err != nil {
		return nil, err
	}
	if !access.CanSee() {
		return nil, ErrNotFound
	}
	if !access.Has(perm) {
		return access, ErrForbidden
	}
	return access, nil
}

func (s *accessServiceImpl) VisibleProjects(ctx context.Context, userID int64) (ProjectFilter, error) {
	isSuperAdmin, err := s.isSuperAdmin(ctx, userID)
	if err != nil {
		return ProjectFilter{}, err
	}
	if isSuperAdmin {
		return ProjectFilter{All: true}, nil
	}
	ids, err := s.queries.ListVisibleProjectIDs(ctx, int32(userID))
	if err != nil {
		return ProjectFilter{}, fmt.Errorf("failed to list visible projects: %w", err)
	}
	filter := ProjectFilter{IDs: make(map[int64]struct{}, len(ids))}
	for _, id := range ids {
		filter.IDs[int64(id)] = struct{}{}
	}
	return filter, nil
}

func (s *accessServiceImpl) ResolveProjectID(ctx context.Context, kind ResourceKind, id string) (int64, error) {
	id = strings.TrimSpace(id)
	var projectID int32
	var err error
	switch kind {
	case ResourceProject:
		n, parseErr := strconv.ParseInt(id, 10, 64)
		if parseErr != nil {
			return 0, ErrNotFound
		}
		return n, nil
	case ResourceTestCase, ResourceTestRun, ResourceTestRunResult, ResourceReport, ResourceDocument:
		parsed, parseErr := uuid.Parse(id)
		if parseErr != nil {
			return 0, ErrNotFound
		}
		switch kind {
		case ResourceTestCase:
			projectID, err = s.queries.ProjectIDForTestCase(ctx, parsed)
		case ResourceTestRun:
			projectID, err = s.queries.ProjectIDForTestRun(ctx, parsed)
		case ResourceTestRunResult:
			projectID, err = s.queries.ProjectIDForTestRunResult(ctx, parsed)
		case ResourceReport:
			projectID, err = s.queries.ProjectIDForReport(ctx, parsed)
		case ResourceDocument:
			projectID, err = s.queries.ProjectIDForDocument(ctx, parsed)
		}
	case ResourceTestPlan, ResourceModule, ResourcePage, ResourceEnvironment:
		n, parseErr := strconv.ParseInt(id, 10, 64)
		if parseErr != nil {
			return 0, ErrNotFound
		}
		switch kind {
		case ResourceTestPlan:
			projectID, err = s.queries.ProjectIDForTestPlan(ctx, n)
		case ResourceModule:
			projectID, err = s.queries.ProjectIDForModule(ctx, int32(n))
		case ResourcePage:
			projectID, err = s.queries.ProjectIDForPage(ctx, int32(n))
		case ResourceEnvironment:
			projectID, err = s.queries.ProjectIDForEnvironment(ctx, int32(n))
		}
	default:
		return 0, fmt.Errorf("unknown resource kind %q", kind)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("failed to find the project of %s %s: %w", kind, id, err)
	}
	if projectID == 0 {
		// e.g. a test case or environment that isn't linked to a project
		return 0, ErrNotFound
	}
	return int64(projectID), nil
}

func (s *accessServiceImpl) HasProjectAccessGrant(ctx context.Context, projectID, userID int64) (bool, error) {
	return s.queries.HasProjectAccessGrant(ctx, dbsqlc.HasProjectAccessGrantParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	})
}

func (s *accessServiceImpl) EnsurePersonalOrg(ctx context.Context, userID int64) (int64, error) {
	if id, err := s.queries.GetPersonalOrgID(ctx, int32(userID)); err == nil {
		return int64(id), nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	user, err := s.queries.GetUser(ctx, int32(userID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	name := strings.TrimSpace(user.DisplayName.String)
	if name == "" {
		name = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}
	var orgID int64
	err = inTx(ctx, s.db, s.queries, s.logger, func(q *dbsqlc.Queries) error {
		var err error
		orgID, err = createOrgWithOwner(ctx, q, dbsqlc.CreateOrgWithKindParams{
			Name:        name,
			CreatedByID: int32(userID),
			IsPersonal:  true,
		})
		return err
	})
	if err != nil {
		// Another request may have created it at the same time
		if id, getErr := s.queries.GetPersonalOrgID(ctx, int32(userID)); getErr == nil {
			return int64(id), nil
		}
		return 0, err
	}
	return orgID, nil
}

func (s *accessServiceImpl) ListPermissions(ctx context.Context) ([]schema.PermissionInfo, error) {
	rows, err := s.queries.ListPermissions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]schema.PermissionInfo, 0, len(rows))
	for _, row := range rows {
		out = append(out, schema.PermissionInfo{Key: row.Key, Description: row.Description})
	}
	return out, nil
}

func (s *accessServiceImpl) ListCollaborators(ctx context.Context, projectID int64) ([]schema.ProjectCollaborator, error) {
	rows, err := s.queries.ListProjectCollaborators(ctx, int32(projectID))
	if err != nil {
		return nil, fmt.Errorf("failed to list collaborators: %w", err)
	}
	out := make([]schema.ProjectCollaborator, 0, len(rows))
	for _, row := range rows {
		out = append(out, schema.NewProjectCollaborator(row))
	}
	return out, nil
}

// grantableRole loads a role of the organization and checks the actor may
// give it to someone: they must have every permission it grants, so nobody can
// hand out more than they have themselves.
func grantableRole(ctx context.Context, q *dbsqlc.Queries, orgID, roleID int64, actorHas func(Permission) bool) (dbsqlc.OrgRole, error) {
	role, err := q.GetOrgRole(ctx, int32(roleID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return role, ruleError("role %d does not exist", roleID)
		}
		return role, err
	}
	if int64(role.OrgID) != orgID {
		return role, ruleError("role %d does not belong to this organization", roleID)
	}
	granted, err := grantsOf(ctx, q, role.IsOwner, role.ID)
	if err != nil {
		return role, err
	}
	for _, p := range AllPermissions {
		if granted.has(p) && !actorHas(p) {
			return role, ruleError("you can't give the %s role: it grants %s, which you don't have", role.Name, p)
		}
	}
	return role, nil
}

func (s *accessServiceImpl) AddCollaborator(ctx context.Context, actor *ProjectAccess, userID, roleID int64) error {
	if !actor.Has(PermProjectManageAccess) {
		return ErrForbidden
	}
	active, err := s.queries.IsUserActive(ctx, int32(userID))
	if err != nil {
		return fmt.Errorf("failed to check user: %w", err)
	}
	if !active {
		return ruleError("user %d does not exist or is deactivated", userID)
	}
	return inTx(ctx, s.db, s.queries, s.logger, func(q *dbsqlc.Queries) error {
		role, err := grantableRole(ctx, q, actor.OrgID, roleID, actor.Has)
		if err != nil {
			return err
		}
		if _, err := q.GetActiveProjectCollaborator(ctx, dbsqlc.GetActiveProjectCollaboratorParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		}); err == nil {
			return ruleError("user %d already collaborates on this project", userID)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := q.AddProjectCollaborator(ctx, dbsqlc.AddProjectCollaboratorParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
			RoleID:    role.ID,
			AddedByID: nullInt32(actor.UserID),
		}); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, projectID: actor.ProjectID, actorID: actor.UserID, targetID: userID,
			action: schema.AccessAuditCollaboratorAdded, newValue: role.Name,
		})
	})
}

func (s *accessServiceImpl) ChangeCollaboratorRole(ctx context.Context, actor *ProjectAccess, userID, roleID int64, reason string) error {
	if !actor.Has(PermProjectManageAccess) {
		return ErrForbidden
	}
	return inTx(ctx, s.db, s.queries, s.logger, func(q *dbsqlc.Queries) error {
		current, err := q.GetActiveProjectCollaborator(ctx, dbsqlc.GetActiveProjectCollaboratorParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		// Taking a role away needs the same rights as giving it
		oldRole, err := grantableRole(ctx, q, actor.OrgID, int64(current.RoleID), actor.Has)
		if err != nil {
			return err
		}
		role, err := grantableRole(ctx, q, actor.OrgID, roleID, actor.Has)
		if err != nil {
			return err
		}
		if role.ID == current.RoleID {
			return nil
		}
		if _, err := q.UpdateProjectCollaboratorRole(ctx, dbsqlc.UpdateProjectCollaboratorRoleParams{
			RoleID:    role.ID,
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		}); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, projectID: actor.ProjectID, actorID: actor.UserID, targetID: userID,
			action: schema.AccessAuditCollaboratorRoleChanged, oldValue: oldRole.Name, newValue: role.Name, reason: reason,
		})
	})
}

func (s *accessServiceImpl) RemoveCollaborator(ctx context.Context, actor *ProjectAccess, userID int64, reason string) error {
	leaving := userID == actor.UserID
	// Collaborators may always leave; removing someone else takes project.manage_access
	if !leaving && !actor.Has(PermProjectManageAccess) {
		return ErrForbidden
	}
	return inTx(ctx, s.db, s.queries, s.logger, func(q *dbsqlc.Queries) error {
		current, err := q.GetActiveProjectCollaborator(ctx, dbsqlc.GetActiveProjectCollaboratorParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		role, err := q.GetOrgRole(ctx, current.RoleID)
		if err != nil {
			return err
		}
		return endCollaboration(ctx, q, actor.OrgID, actor.ProjectID, actor.UserID, userID, role.Name, reason)
	})
}

func endCollaboration(ctx context.Context, q *dbsqlc.Queries, orgID, projectID, actorID, userID int64, roleName, reason string) error {
	if _, err := q.RemoveProjectCollaborator(ctx, dbsqlc.RemoveProjectCollaboratorParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	}); err != nil {
		return err
	}
	if err := q.DeactivateProjectTestersWithoutAccess(ctx, int32(projectID)); err != nil {
		return err
	}
	return audit(ctx, q, auditEntry{
		orgID: orgID, projectID: projectID, actorID: actorID, targetID: userID,
		action: schema.AccessAuditCollaboratorRemoved, oldValue: roleName, reason: reason,
	})
}

func (s *accessServiceImpl) SetVisibility(ctx context.Context, actor *ProjectAccess, isPublic bool, reason string) error {
	if !actor.Has(PermProjectManageAccess) {
		return ErrForbidden
	}
	if actor.IsPublic == isPublic {
		return nil
	}
	return inTx(ctx, s.db, s.queries, s.logger, func(q *dbsqlc.Queries) error {
		if _, err := q.SetProjectVisibility(ctx, dbsqlc.SetProjectVisibilityParams{
			IsPublic: sql.NullBool{Bool: isPublic, Valid: true},
			ID:       int32(actor.ProjectID),
		}); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, projectID: actor.ProjectID, actorID: actor.UserID,
			action:   schema.AccessAuditVisibilityChanged,
			oldValue: visibilityName(actor.IsPublic), newValue: visibilityName(isPublic), reason: reason,
		})
	})
}

func (s *accessServiceImpl) TransferProject(ctx context.Context, actor *ProjectAccess, orgID int64, reason string) error {
	if !actor.Has(PermProjectTransfer) {
		return ErrForbidden
	}
	if orgID == actor.OrgID {
		return ruleError("the project already belongs to this organization")
	}
	// The project must be welcome in its new organization
	target, err := s.OrgAccess(ctx, actor.UserID, orgID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ruleError("organization %d does not exist", orgID)
		}
		return err
	}
	if !target.CanSee() || !target.Has(PermProjectCreate) {
		return ruleError("you need permission to create projects in %s to move a project there", target.Name)
	}
	return inTx(ctx, s.db, s.queries, s.logger, func(q *dbsqlc.Queries) error {
		if _, err := q.SetProjectOrg(ctx, dbsqlc.SetProjectOrgParams{OrgID: int32(orgID), ID: int32(actor.ProjectID)}); err != nil {
			return err
		}
		// Collaborators hold roles of the old organization, so they are removed
		removed, err := q.RemoveAllProjectCollaborators(ctx, int32(actor.ProjectID))
		if err != nil {
			return err
		}
		for _, userID := range removed {
			if err := audit(ctx, q, auditEntry{
				orgID: actor.OrgID, projectID: actor.ProjectID, actorID: actor.UserID, targetID: int64(userID),
				action: schema.AccessAuditCollaboratorRemoved, reason: "project moved to " + target.Name,
			}); err != nil {
				return err
			}
		}
		if err := q.DeactivateProjectTestersWithoutAccess(ctx, int32(actor.ProjectID)); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: orgID, projectID: actor.ProjectID, actorID: actor.UserID,
			action: schema.AccessAuditProjectTransferred, oldValue: actor.OrgName, newValue: target.Name, reason: reason,
		})
	})
}

func (s *accessServiceImpl) ListProjectAudit(ctx context.Context, projectID int64, page, pageSize int) ([]schema.AccessAuditEntry, int64, error) {
	page, pageSize = auditPage(page, pageSize)
	rows, err := s.queries.ListProjectAccessAudit(ctx, dbsqlc.ListProjectAccessAuditParams{
		ProjectID: sql.NullInt32{Int32: int32(projectID), Valid: true},
		Limit:     int32(pageSize),
		Offset:    int32((page - 1) * pageSize),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list the access audit log: %w", err)
	}
	total, err := s.queries.CountProjectAccessAudit(ctx, sql.NullInt32{Int32: int32(projectID), Valid: true})
	if err != nil {
		return nil, 0, err
	}
	entries := make([]schema.AccessAuditEntry, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, auditEntryResponse(r.ID, r.OrgID, r.ProjectID, r.ActorUserID, r.TargetUserID,
			r.Action, r.OldValue, r.NewValue, r.Reason, r.CreatedAt, r.ActorName, r.TargetName))
	}
	return entries, total, nil
}

func visibilityName(isPublic bool) string {
	if isPublic {
		return "public"
	}
	return "private"
}
