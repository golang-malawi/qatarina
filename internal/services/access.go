package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/google/uuid"
)

// Permission is the level of access an action on a project needs.
type Permission int

const (
	// PermissionView reads a project and its contents
	PermissionView Permission = iota + 1
	// PermissionEdit creates and changes anything that isn't destructive
	PermissionEdit
	// PermissionAdmin deletes things, manages members and changes settings
	PermissionAdmin
)

func (p Permission) String() string {
	switch p {
	case PermissionView:
		return "view"
	case PermissionEdit:
		return "edit"
	case PermissionAdmin:
		return "admin"
	}
	return "unknown"
}

// AccessRuleError is a request the caller may make but that breaks one of the
// access rules, e.g. demoting the project owner. Handlers report it as a
// conflict with its message.
type AccessRuleError struct {
	Message string
}

func (e *AccessRuleError) Error() string { return e.Message }

func ruleError(format string, args ...any) error {
	return &AccessRuleError{Message: fmt.Sprintf(format, args...)}
}

// ProjectAccess is what one user may do on one project.
type ProjectAccess struct {
	ProjectID    int64
	UserID       int64
	IsPublic     bool
	IsActive     bool
	OwnerUserID  int64
	Role         schema.ProjectRole // empty when the user isn't a member
	IsSuperAdmin bool
}

func (a *ProjectAccess) IsMember() bool { return a.Role != "" }
func (a *ProjectAccess) IsOwner() bool  { return a.OwnerUserID == a.UserID }

func (a *ProjectAccess) CanView() bool {
	return a.IsSuperAdmin || a.IsPublic || a.IsMember()
}

func (a *ProjectAccess) CanEdit() bool {
	return a.IsSuperAdmin || a.Role == schema.ProjectRoleAdmin || a.Role == schema.ProjectRoleEditor
}

func (a *ProjectAccess) CanAdmin() bool {
	return a.IsSuperAdmin || a.Role == schema.ProjectRoleAdmin
}

func (a *ProjectAccess) CanTransferOwnership() bool {
	return a.IsSuperAdmin || a.IsOwner()
}

func (a *ProjectAccess) Allows(p Permission) bool {
	switch p {
	case PermissionView:
		return a.CanView()
	case PermissionEdit:
		return a.CanEdit()
	case PermissionAdmin:
		return a.CanAdmin()
	}
	return false
}

func (a *ProjectAccess) Response() schema.ProjectAccessResponse {
	return schema.ProjectAccessResponse{
		ProjectID:            int32(a.ProjectID),
		Role:                 string(a.Role),
		IsMember:             a.IsMember(),
		IsOwner:              a.IsOwner(),
		IsSuperAdmin:         a.IsSuperAdmin,
		IsPublic:             a.IsPublic,
		CanView:              a.CanView(),
		CanEdit:              a.CanEdit(),
		CanAdmin:             a.CanAdmin(),
		CanTransferOwnership: a.CanTransferOwnership(),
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
	// VisibleProjects returns the projects a user can see.
	VisibleProjects(ctx context.Context, userID int64) (ProjectFilter, error)
	// ResolveProjectID finds the project that something belongs to. It returns
	// ErrNotFound when it doesn't exist.
	ResolveProjectID(ctx context.Context, kind ResourceKind, id string) (int64, error)

	// AddCreatorAsAdmin makes a new project's creator its first admin. It runs
	// on the caller's queries so it can share the project's transaction.
	AddCreatorAsAdmin(ctx context.Context, q *dbsqlc.Queries, projectID, userID int64) error

	ListMembers(ctx context.Context, projectID int64) ([]schema.ProjectMember, error)
	AddMember(ctx context.Context, actor *ProjectAccess, userID int64, role schema.ProjectRole) error
	ChangeMemberRole(ctx context.Context, actor *ProjectAccess, userID int64, role schema.ProjectRole, reason string) error
	RemoveMember(ctx context.Context, actor *ProjectAccess, userID int64, reason string) error
	TransferOwnership(ctx context.Context, actor *ProjectAccess, newOwnerID int64, reason string) error
	SetVisibility(ctx context.Context, actor *ProjectAccess, isPublic bool, reason string) error
	ListAudit(ctx context.Context, projectID int64, page, pageSize int) ([]schema.ProjectAccessAuditEntry, int64, error)

	// OwnedProjects lists the projects a user owns, with who could take each over.
	OwnedProjects(ctx context.Context, userID int64) ([]schema.OwnedProject, error)
	// DeleteUser deactivates an account, first handing over or settling the
	// projects it owns and ending its memberships.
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
	isSuperAdmin, err := s.queries.IsUserSuperAdmin(ctx, int32(userID))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("failed to load user: %w", err)
	}
	return &ProjectAccess{
		ProjectID:    int64(row.ProjectID),
		UserID:       userID,
		IsPublic:     row.IsPublic,
		IsActive:     row.IsActive,
		OwnerUserID:  int64(row.OwnerUserID),
		Role:         schema.ProjectRole(row.Role),
		IsSuperAdmin: isSuperAdmin,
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
	if !access.Allows(perm) {
		return access, ErrForbidden
	}
	return access, nil
}

func (s *accessServiceImpl) VisibleProjects(ctx context.Context, userID int64) (ProjectFilter, error) {
	isSuperAdmin, err := s.queries.IsUserSuperAdmin(ctx, int32(userID))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ProjectFilter{}, fmt.Errorf("failed to load user: %w", err)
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
		var n int64
		n, err = strconv.ParseInt(id, 10, 64)
		if err != nil {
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

func (s *accessServiceImpl) AddCreatorAsAdmin(ctx context.Context, q *dbsqlc.Queries, projectID, userID int64) error {
	if _, err := q.AddProjectMember(ctx, dbsqlc.AddProjectMemberParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
		Role:      string(schema.ProjectRoleAdmin),
	}); err != nil {
		return fmt.Errorf("failed to add the project creator as admin: %w", err)
	}
	return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
		ProjectID:    int32(projectID),
		ActorUserID:  nullInt32(userID),
		TargetUserID: nullInt32(userID),
		Action:       schema.AccessAuditMemberAdded,
		NewValue:     nullString(string(schema.ProjectRoleAdmin)),
		Reason:       nullString("project created"),
	})
}

func (s *accessServiceImpl) ListMembers(ctx context.Context, projectID int64) ([]schema.ProjectMember, error) {
	rows, err := s.queries.ListProjectMembers(ctx, int32(projectID))
	if err != nil {
		return nil, fmt.Errorf("failed to list project members: %w", err)
	}
	members := make([]schema.ProjectMember, 0, len(rows))
	for _, row := range rows {
		members = append(members, schema.NewProjectMember(row))
	}
	return members, nil
}

func (s *accessServiceImpl) AddMember(ctx context.Context, actor *ProjectAccess, userID int64, role schema.ProjectRole) error {
	if !actor.CanAdmin() {
		return ErrForbidden
	}
	if !role.Valid() {
		return ruleError("role must be admin, editor or viewer")
	}
	active, err := s.queries.IsUserActive(ctx, int32(userID))
	if err != nil {
		return fmt.Errorf("failed to check user: %w", err)
	}
	if !active {
		return ruleError("user %d does not exist or is deactivated", userID)
	}
	return s.inTx(ctx, func(q *dbsqlc.Queries) error {
		if _, err := q.GetActiveProjectMember(ctx, dbsqlc.GetActiveProjectMemberParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		}); err == nil {
			return ruleError("user %d is already a member of this project", userID)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := q.AddProjectMember(ctx, dbsqlc.AddProjectMemberParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
			Role:      string(role),
			AddedByID: nullInt32(actor.UserID),
		}); err != nil {
			return err
		}
		return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
			ProjectID:    int32(actor.ProjectID),
			ActorUserID:  nullInt32(actor.UserID),
			TargetUserID: nullInt32(userID),
			Action:       schema.AccessAuditMemberAdded,
			NewValue:     nullString(string(role)),
		})
	})
}

func (s *accessServiceImpl) ChangeMemberRole(ctx context.Context, actor *ProjectAccess, userID int64, role schema.ProjectRole, reason string) error {
	if !actor.CanAdmin() {
		return ErrForbidden
	}
	if !role.Valid() {
		return ruleError("role must be admin, editor or viewer")
	}
	if userID == actor.OwnerUserID && role != schema.ProjectRoleAdmin {
		return ruleError("the project owner is always an admin; transfer ownership before changing their role")
	}
	return s.inTx(ctx, func(q *dbsqlc.Queries) error {
		member, err := q.GetActiveProjectMember(ctx, dbsqlc.GetActiveProjectMemberParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if member.Role == string(role) {
			return nil
		}
		if member.Role == string(schema.ProjectRoleAdmin) {
			if err := ensureAnotherAdmin(ctx, q, actor.ProjectID); err != nil {
				return err
			}
		}
		if _, err := q.UpdateProjectMemberRole(ctx, dbsqlc.UpdateProjectMemberRoleParams{
			Role:      string(role),
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		}); err != nil {
			return err
		}
		return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
			ProjectID:    int32(actor.ProjectID),
			ActorUserID:  nullInt32(actor.UserID),
			TargetUserID: nullInt32(userID),
			Action:       schema.AccessAuditRoleChanged,
			OldValue:     nullString(member.Role),
			NewValue:     nullString(string(role)),
			Reason:       nullString(reason),
		})
	})
}

func (s *accessServiceImpl) RemoveMember(ctx context.Context, actor *ProjectAccess, userID int64, reason string) error {
	leaving := userID == actor.UserID
	// Members may always leave; removing someone else takes an admin
	if !leaving && !actor.CanAdmin() {
		return ErrForbidden
	}
	if userID == actor.OwnerUserID {
		if leaving {
			return ruleError("the project owner can't leave; transfer ownership first")
		}
		return ruleError("the project owner can't be removed; transfer ownership first")
	}
	return s.inTx(ctx, func(q *dbsqlc.Queries) error {
		member, err := q.GetActiveProjectMember(ctx, dbsqlc.GetActiveProjectMemberParams{
			ProjectID: int32(actor.ProjectID),
			UserID:    int32(userID),
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if member.Role == string(schema.ProjectRoleAdmin) {
			if err := ensureAnotherAdmin(ctx, q, actor.ProjectID); err != nil {
				return err
			}
		}
		return endMembership(ctx, q, actor.ProjectID, actor.UserID, userID, member.Role, reason)
	})
}

func (s *accessServiceImpl) TransferOwnership(ctx context.Context, actor *ProjectAccess, newOwnerID int64, reason string) error {
	if !actor.CanTransferOwnership() {
		return ErrForbidden
	}
	if newOwnerID == actor.OwnerUserID {
		return ruleError("user %d already owns this project", newOwnerID)
	}
	return s.inTx(ctx, func(q *dbsqlc.Queries) error {
		return transferOwnership(ctx, q, actor.ProjectID, actor.UserID, actor.OwnerUserID, newOwnerID, reason)
	})
}

func (s *accessServiceImpl) SetVisibility(ctx context.Context, actor *ProjectAccess, isPublic bool, reason string) error {
	if !actor.CanAdmin() {
		return ErrForbidden
	}
	if actor.IsPublic == isPublic {
		return nil
	}
	return s.inTx(ctx, func(q *dbsqlc.Queries) error {
		if _, err := q.SetProjectVisibility(ctx, dbsqlc.SetProjectVisibilityParams{
			IsPublic: sql.NullBool{Bool: isPublic, Valid: true},
			ID:       int32(actor.ProjectID),
		}); err != nil {
			return err
		}
		return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
			ProjectID:   int32(actor.ProjectID),
			ActorUserID: nullInt32(actor.UserID),
			Action:      schema.AccessAuditVisibilityChanged,
			OldValue:    nullString(visibilityName(actor.IsPublic)),
			NewValue:    nullString(visibilityName(isPublic)),
			Reason:      nullString(reason),
		})
	})
}

func (s *accessServiceImpl) ListAudit(ctx context.Context, projectID int64, page, pageSize int) ([]schema.ProjectAccessAuditEntry, int64, error) {
	page = max(page, 1)
	pageSize = min(max(pageSize, 1), 100)
	rows, err := s.queries.ListProjectAccessAudit(ctx, dbsqlc.ListProjectAccessAuditParams{
		ProjectID: int32(projectID),
		Limit:     int32(pageSize),
		Offset:    int32((page - 1) * pageSize),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list the access audit log: %w", err)
	}
	total, err := s.queries.CountProjectAccessAudit(ctx, int32(projectID))
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count the access audit log: %w", err)
	}
	entries := make([]schema.ProjectAccessAuditEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, schema.NewProjectAccessAuditEntry(row))
	}
	return entries, total, nil
}

func (s *accessServiceImpl) OwnedProjects(ctx context.Context, userID int64) ([]schema.OwnedProject, error) {
	return ownedProjects(ctx, s.queries, userID)
}

func ownedProjects(ctx context.Context, q *dbsqlc.Queries, userID int64) ([]schema.OwnedProject, error) {
	owned, err := q.ListProjectsOwnedByUser(ctx, int32(userID))
	if err != nil {
		return nil, fmt.Errorf("failed to list owned projects: %w", err)
	}
	projects := make([]schema.OwnedProject, 0, len(owned))
	for _, p := range owned {
		others, err := q.CountOtherActiveProjectMembers(ctx, dbsqlc.CountOtherActiveProjectMembersParams{
			ProjectID: p.ID,
			UserID:    int32(userID),
		})
		if err != nil {
			return nil, err
		}
		members, err := q.ListProjectMembers(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		candidates := make([]schema.ProjectMember, 0)
		for _, m := range members {
			if m.UserID != int32(userID) && m.Role == string(schema.ProjectRoleAdmin) && !m.UserDeleted {
				candidates = append(candidates, schema.NewProjectMember(m))
			}
		}
		projects = append(projects, schema.OwnedProject{
			ProjectID:          p.ID,
			Title:              p.Title,
			OtherMemberCount:   others,
			CandidateNewOwners: candidates,
		})
	}
	return projects, nil
}

func (s *accessServiceImpl) DeleteUser(ctx context.Context, actorID, userID int64, request *schema.DeleteUserRequest) error {
	if request == nil {
		request = &schema.DeleteUserRequest{}
	}
	selfDeletion := actorID == userID
	if !selfDeletion {
		isSuperAdmin, err := s.queries.IsUserSuperAdmin(ctx, int32(actorID))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !isSuperAdmin {
			return ErrForbidden
		}
	}
	decisions := make(map[int64]schema.OwnedProjectDecision, len(request.Projects))
	for _, d := range request.Projects {
		decisions[d.ProjectID] = d
	}
	reason := strings.TrimSpace(request.Reason)
	if reason == "" {
		reason = "owner account deleted"
	}

	return s.inTx(ctx, func(q *dbsqlc.Queries) error {
		projects, err := ownedProjects(ctx, q, userID)
		if err != nil {
			return err
		}
		for _, p := range projects {
			projectID := int64(p.ProjectID)
			decision := decisions[projectID]
			if selfDeletion {
				if p.OtherMemberCount > 0 {
					return ruleError("you own %q, which has other members; transfer its ownership before deleting your account", p.Title)
				}
				if decision.DeleteProject {
					if _, err := q.DeleteProject(ctx, p.ProjectID); err != nil {
						return fmt.Errorf("failed to delete project %d: %w", projectID, err)
					}
					continue
				}
				// Keeping the project is the default: it becomes inactive
				if _, err := q.ArchiveProject(ctx, p.ProjectID); err != nil {
					return fmt.Errorf("failed to archive project %d: %w", projectID, err)
				}
				continue
			}

			// A super admin is deleting someone else's account
			newOwnerID := decision.NewOwnerID
			if len(p.CandidateNewOwners) > 0 {
				if newOwnerID == 0 {
					return ruleError("choose a new owner for %q from its admins", p.Title)
				}
			} else {
				if newOwnerID != 0 && newOwnerID != actorID {
					return ruleError("%q has no other admin; you will become its temporary owner", p.Title)
				}
				// No other admin: the super admin becomes the temporary owner
				newOwnerID = actorID
				if err := ensureAdminMember(ctx, q, projectID, actorID, reason); err != nil {
					return err
				}
			}
			if err := transferOwnership(ctx, q, projectID, actorID, userID, newOwnerID, reason); err != nil {
				return err
			}
		}

		// End every membership the user still has, keeping the rows for history
		memberships, err := q.ListActiveMembershipsForUser(ctx, int32(userID))
		if err != nil {
			return err
		}
		for _, m := range memberships {
			if err := endMembership(ctx, q, int64(m.ProjectID), actorID, userID, m.Role, reason); err != nil {
				return err
			}
		}

		rows, err := q.DeleteUser(ctx, int32(userID))
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// transferOwnership makes newOwnerID the owner. They must already be an admin;
// the previous owner stays an admin until they leave.
func transferOwnership(ctx context.Context, q *dbsqlc.Queries, projectID, actorID, oldOwnerID, newOwnerID int64, reason string) error {
	member, err := q.GetActiveProjectMember(ctx, dbsqlc.GetActiveProjectMemberParams{
		ProjectID: int32(projectID),
		UserID:    int32(newOwnerID),
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ruleError("the new owner must already be an admin of the project")
		}
		return err
	}
	if member.Role != string(schema.ProjectRoleAdmin) {
		return ruleError("the new owner must already be an admin of the project")
	}
	active, err := q.IsUserActive(ctx, int32(newOwnerID))
	if err != nil {
		return err
	}
	if !active {
		return ruleError("the new owner's account is deactivated")
	}
	if _, err := q.SetProjectOwner(ctx, dbsqlc.SetProjectOwnerParams{
		OwnerUserID: int32(newOwnerID),
		ID:          int32(projectID),
	}); err != nil {
		return err
	}
	return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
		ProjectID:    int32(projectID),
		ActorUserID:  nullInt32(actorID),
		TargetUserID: nullInt32(newOwnerID),
		Action:       schema.AccessAuditOwnershipTransferred,
		OldValue:     nullString(strconv.FormatInt(oldOwnerID, 10)),
		NewValue:     nullString(strconv.FormatInt(newOwnerID, 10)),
		Reason:       nullString(reason),
	})
}

// ensureAdminMember makes userID an admin of the project, adding or promoting
// them as needed.
func ensureAdminMember(ctx context.Context, q *dbsqlc.Queries, projectID, userID int64, reason string) error {
	member, err := q.GetActiveProjectMember(ctx, dbsqlc.GetActiveProjectMemberParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if member.Role == string(schema.ProjectRoleAdmin) {
			return nil
		}
		if _, err := q.UpdateProjectMemberRole(ctx, dbsqlc.UpdateProjectMemberRoleParams{
			Role:      string(schema.ProjectRoleAdmin),
			ProjectID: int32(projectID),
			UserID:    int32(userID),
		}); err != nil {
			return err
		}
		return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
			ProjectID:    int32(projectID),
			ActorUserID:  nullInt32(userID),
			TargetUserID: nullInt32(userID),
			Action:       schema.AccessAuditRoleChanged,
			OldValue:     nullString(member.Role),
			NewValue:     nullString(string(schema.ProjectRoleAdmin)),
			Reason:       nullString(reason),
		})
	}
	if _, err := q.AddProjectMember(ctx, dbsqlc.AddProjectMemberParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
		Role:      string(schema.ProjectRoleAdmin),
		AddedByID: nullInt32(userID),
	}); err != nil {
		return err
	}
	return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
		ProjectID:    int32(projectID),
		ActorUserID:  nullInt32(userID),
		TargetUserID: nullInt32(userID),
		Action:       schema.AccessAuditMemberAdded,
		NewValue:     nullString(string(schema.ProjectRoleAdmin)),
		Reason:       nullString(reason),
	})
}

// endMembership ends a membership, and the tester assignment that depends on it.
func endMembership(ctx context.Context, q *dbsqlc.Queries, projectID, actorID, userID int64, oldRole, reason string) error {
	if _, err := q.RemoveProjectMember(ctx, dbsqlc.RemoveProjectMemberParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	}); err != nil {
		return err
	}
	if _, err := q.DeactivateProjectTester(ctx, dbsqlc.DeactivateProjectTesterParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	}); err != nil {
		return err
	}
	return q.InsertProjectAccessAudit(ctx, dbsqlc.InsertProjectAccessAuditParams{
		ProjectID:    int32(projectID),
		ActorUserID:  nullInt32(actorID),
		TargetUserID: nullInt32(userID),
		Action:       schema.AccessAuditMemberRemoved,
		OldValue:     nullString(oldRole),
		Reason:       nullString(reason),
	})
}

// ensureAnotherAdmin stops the last admin from being demoted or removed.
func ensureAnotherAdmin(ctx context.Context, q *dbsqlc.Queries, projectID int64) error {
	admins, err := q.CountProjectAdmins(ctx, int32(projectID))
	if err != nil {
		return err
	}
	if admins <= 1 {
		return ruleError("a project must always have at least one admin")
	}
	return nil
}

func (s *accessServiceImpl) inTx(ctx context.Context, fn func(q *dbsqlc.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := fn(s.queries.WithTx(tx)); err != nil {
		var ruleErr *AccessRuleError
		if !errors.As(err, &ruleErr) && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrForbidden) {
			s.logger.Error(accessModule, "failed to change project access", "error", err)
		}
		return err
	}
	return tx.Commit()
}

func visibilityName(isPublic bool) string {
	if isPublic {
		return "public"
	}
	return "private"
}

func nullInt32(v int64) sql.NullInt32 {
	return sql.NullInt32{Int32: int32(v), Valid: v != 0}
}

func nullString(v string) sql.NullString {
	v = strings.TrimSpace(v)
	return sql.NullString{String: v, Valid: v != ""}
}
