package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
)

// OrgService manages organizations, their members and their roles. Every
// method that changes something takes the caller's *OrgAccess and checks the
// permission it needs.
type OrgService interface {
	// Create makes a team organization with the predefined roles, owned by its creator.
	Create(ctx context.Context, req schema.CreateOrgRequest, userID int64) (*schema.Org, error)
	GetOne(ctx context.Context, id int64) (*schema.Org, error)
	// ListForUser lists the organizations a user belongs to; super admins get every one.
	ListForUser(ctx context.Context, userID int64) ([]schema.Org, error)
	Update(ctx context.Context, actor *OrgAccess, req schema.UpdateOrgRequest) error
	// DeleteOrg deletes an organization that has no projects. Personal ones can't be deleted.
	DeleteOrg(ctx context.Context, actor *OrgAccess) error
	ListProjects(ctx context.Context, orgID int64) ([]dbsqlc.Project, error)

	ListMembers(ctx context.Context, orgID int64) ([]schema.OrgMember, error)
	AddMember(ctx context.Context, actor *OrgAccess, userID, roleID int64) error
	ChangeMemberRole(ctx context.Context, actor *OrgAccess, userID, roleID int64, reason string) error
	RemoveMember(ctx context.Context, actor *OrgAccess, userID int64, reason string) error

	ListRoles(ctx context.Context, orgID int64) ([]schema.OrgRole, error)
	CreateRole(ctx context.Context, actor *OrgAccess, req schema.SaveOrgRoleRequest) (*schema.OrgRole, error)
	UpdateRole(ctx context.Context, actor *OrgAccess, roleID int64, req schema.SaveOrgRoleRequest) error
	DeleteRole(ctx context.Context, actor *OrgAccess, roleID int64) error

	ListAudit(ctx context.Context, orgID int64, page, pageSize int) ([]schema.AccessAuditEntry, int64, error)
}

type orgServiceImpl struct {
	db      *sql.DB
	queries *dbsqlc.Queries
	logger  logging.Logger
}

func NewOrgService(db *sql.DB, queries *dbsqlc.Queries, logger logging.Logger) OrgService {
	return &orgServiceImpl{db: db, queries: queries, logger: logger}
}

func (o *orgServiceImpl) tx(ctx context.Context, fn func(q *dbsqlc.Queries) error) error {
	return inTx(ctx, o.db, o.queries, o.logger, fn)
}

func (o *orgServiceImpl) Create(ctx context.Context, req schema.CreateOrgRequest, userID int64) (*schema.Org, error) {
	var orgID int64
	err := o.tx(ctx, func(q *dbsqlc.Queries) error {
		var err error
		orgID, err = createOrgWithOwner(ctx, q, dbsqlc.CreateOrgWithKindParams{
			Name:        strings.TrimSpace(req.Name),
			Address:     common.NullString(req.Address),
			Country:     common.NullString(req.Country),
			GithubUrl:   common.NullString(req.GithubURL),
			WebsiteUrl:  common.NullString(req.WebsiteURL),
			CreatedByID: int32(userID),
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create org: %w", err)
	}
	return o.GetOne(ctx, orgID)
}

func (o *orgServiceImpl) GetOne(ctx context.Context, id int64) (*schema.Org, error) {
	row, err := o.queries.GetOrgDetails(ctx, int32(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get org with id %d: %w", id, err)
	}
	org := orgResponse(row.ID, row.Name, row.Address, row.Country, row.GithubUrl, row.WebsiteUrl,
		row.CreatedByID, row.CreatedAt, row.UpdatedAt, row.IsPersonal, row.MemberCount, row.ProjectCount)
	return &org, nil
}

func (o *orgServiceImpl) ListForUser(ctx context.Context, userID int64) ([]schema.Org, error) {
	isSuperAdmin, err := o.queries.IsUserSuperAdmin(ctx, int32(userID))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if isSuperAdmin {
		rows, err := o.queries.ListAllOrgsWithCounts(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list orgs: %w", err)
		}
		out := make([]schema.Org, 0, len(rows))
		for _, r := range rows {
			out = append(out, orgResponse(r.ID, r.Name, r.Address, r.Country, r.GithubUrl, r.WebsiteUrl,
				r.CreatedByID, r.CreatedAt, r.UpdatedAt, r.IsPersonal, r.MemberCount, r.ProjectCount))
		}
		return out, nil
	}
	rows, err := o.queries.ListOrgsForUser(ctx, int32(userID))
	if err != nil {
		return nil, fmt.Errorf("failed to list orgs: %w", err)
	}
	out := make([]schema.Org, 0, len(rows))
	for _, r := range rows {
		org := orgResponse(r.ID, r.Name, r.Address, r.Country, r.GithubUrl, r.WebsiteUrl,
			r.CreatedByID, r.CreatedAt, r.UpdatedAt, r.IsPersonal, r.MemberCount, r.ProjectCount)
		org.RoleID = r.RoleID
		org.RoleName = r.RoleName
		out = append(out, org)
	}
	return out, nil
}

func orgResponse(id int32, name string, address, country, githubURL, websiteURL sql.NullString,
	createdBy int32, createdAt time.Time, updatedAt sql.NullTime, isPersonal bool, members, projects int64) schema.Org {
	return schema.Org{
		ID:           id,
		Name:         name,
		Address:      address.String,
		Country:      country.String,
		GithubURL:    githubURL.String,
		WebsiteURL:   websiteURL.String,
		CreatedBy:    int64(createdBy),
		CreatedAt:    common.FormatSqlDateTime(createdAt),
		UpdatedAt:    common.FormatNullDateTime(updatedAt),
		IsPersonal:   isPersonal,
		MemberCount:  members,
		ProjectCount: projects,
	}
}

func (o *orgServiceImpl) Update(ctx context.Context, actor *OrgAccess, req schema.UpdateOrgRequest) error {
	if !actor.Has(PermOrgUpdate) {
		return ErrForbidden
	}
	err := o.queries.UpdateOrg(ctx, dbsqlc.UpdateOrgParams{
		ID:         int32(actor.OrgID),
		Name:       strings.TrimSpace(req.Name),
		Address:    common.NullString(req.Address),
		Country:    common.NullString(req.Country),
		GithubUrl:  common.NullString(req.GithubURL),
		WebsiteUrl: common.NullString(req.WebsiteURL),
	})
	if err != nil {
		return fmt.Errorf("failed to update org with id %d: %w", actor.OrgID, err)
	}
	return nil
}

func (o *orgServiceImpl) DeleteOrg(ctx context.Context, actor *OrgAccess) error {
	if !actor.Has(PermOrgDelete) {
		return ErrForbidden
	}
	if actor.IsPersonal {
		return ruleError("a personal organization can't be deleted")
	}
	projects, err := o.queries.CountOrgProjects(ctx, int32(actor.OrgID))
	if err != nil {
		return err
	}
	if projects > 0 {
		return ruleError("%s still has %d projects; move or delete them first", actor.Name, projects)
	}
	if err := o.queries.DeleteOrg(ctx, int32(actor.OrgID)); err != nil {
		return fmt.Errorf("failed to delete org with id %d: %w", actor.OrgID, err)
	}
	return nil
}

func (o *orgServiceImpl) ListProjects(ctx context.Context, orgID int64) ([]dbsqlc.Project, error) {
	return o.queries.ListOrgProjects(ctx, int32(orgID))
}

func (o *orgServiceImpl) ListMembers(ctx context.Context, orgID int64) ([]schema.OrgMember, error) {
	rows, err := o.queries.ListOrgMembers(ctx, int32(orgID))
	if err != nil {
		return nil, fmt.Errorf("failed to list members: %w", err)
	}
	out := make([]schema.OrgMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, schema.NewOrgMember(r))
	}
	return out, nil
}

// assignableRole loads a role of the organization that the actor may give or take away.
func assignableRole(ctx context.Context, q *dbsqlc.Queries, actor *OrgAccess, roleID int64) (dbsqlc.OrgRole, error) {
	role, err := grantableRole(ctx, q, actor.OrgID, roleID, actor.Has)
	if err != nil {
		return role, err
	}
	if role.IsOwner && !actor.ManagesOwners() {
		return role, ruleError("only an owner can make someone an owner or change an owner's role")
	}
	return role, nil
}

func (o *orgServiceImpl) AddMember(ctx context.Context, actor *OrgAccess, userID, roleID int64) error {
	if !actor.Has(PermOrgManageMembers) {
		return ErrForbidden
	}
	if actor.IsPersonal {
		return ruleError("a personal organization has only its owner; add collaborators to its projects or move them to a team organization")
	}
	active, err := o.queries.IsUserActive(ctx, int32(userID))
	if err != nil {
		return fmt.Errorf("failed to check user: %w", err)
	}
	if !active {
		return ruleError("user %d does not exist or is deactivated", userID)
	}
	return o.tx(ctx, func(q *dbsqlc.Queries) error {
		role, err := assignableRole(ctx, q, actor, roleID)
		if err != nil {
			return err
		}
		if _, err := q.GetActiveOrgMember(ctx, dbsqlc.GetActiveOrgMemberParams{OrgID: int32(actor.OrgID), UserID: int32(userID)}); err == nil {
			return ruleError("user %d is already a member of %s", userID, actor.Name)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := q.AddOrgMember(ctx, dbsqlc.AddOrgMemberParams{
			OrgID: int32(actor.OrgID), UserID: int32(userID), RoleID: role.ID, AddedByID: nullInt32(actor.UserID),
		}); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, actorID: actor.UserID, targetID: userID,
			action: schema.AccessAuditMemberAdded, newValue: role.Name,
		})
	})
}

func (o *orgServiceImpl) ChangeMemberRole(ctx context.Context, actor *OrgAccess, userID, roleID int64, reason string) error {
	if !actor.Has(PermOrgManageMembers) {
		return ErrForbidden
	}
	return o.tx(ctx, func(q *dbsqlc.Queries) error {
		member, err := q.GetActiveOrgMember(ctx, dbsqlc.GetActiveOrgMemberParams{OrgID: int32(actor.OrgID), UserID: int32(userID)})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		// Taking a role away needs the same rights as giving it
		if _, err := assignableRole(ctx, q, actor, int64(member.RoleID)); err != nil {
			return err
		}
		role, err := assignableRole(ctx, q, actor, roleID)
		if err != nil {
			return err
		}
		if role.ID == member.RoleID {
			return nil
		}
		if member.IsOwner {
			if err := ensureAnotherOwner(ctx, q, actor.OrgID); err != nil {
				return err
			}
		}
		if _, err := q.UpdateOrgMemberRole(ctx, dbsqlc.UpdateOrgMemberRoleParams{
			RoleID: role.ID, OrgID: int32(actor.OrgID), UserID: int32(userID),
		}); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, actorID: actor.UserID, targetID: userID,
			action: schema.AccessAuditRoleChanged, oldValue: member.RoleName, newValue: role.Name, reason: reason,
		})
	})
}

func (o *orgServiceImpl) RemoveMember(ctx context.Context, actor *OrgAccess, userID int64, reason string) error {
	leaving := userID == actor.UserID
	// Members may always leave; removing someone else takes org.manage_members
	if !leaving && !actor.Has(PermOrgManageMembers) {
		return ErrForbidden
	}
	if actor.IsPersonal {
		return ruleError("the owner of a personal organization can't leave it")
	}
	return o.tx(ctx, func(q *dbsqlc.Queries) error {
		member, err := q.GetActiveOrgMember(ctx, dbsqlc.GetActiveOrgMemberParams{OrgID: int32(actor.OrgID), UserID: int32(userID)})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if !leaving {
			if _, err := assignableRole(ctx, q, actor, int64(member.RoleID)); err != nil {
				return err
			}
		}
		if member.IsOwner {
			if err := ensureAnotherOwner(ctx, q, actor.OrgID); err != nil {
				return err
			}
		}
		if _, err := q.RemoveOrgMember(ctx, dbsqlc.RemoveOrgMemberParams{OrgID: int32(actor.OrgID), UserID: int32(userID)}); err != nil {
			return err
		}
		if err := q.DeactivateOrgTestersWithoutAccess(ctx, int32(actor.OrgID)); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, actorID: actor.UserID, targetID: userID,
			action: schema.AccessAuditMemberRemoved, oldValue: member.RoleName, reason: reason,
		})
	})
}

// ensureAnotherOwner stops the last owner from being demoted or removed.
func ensureAnotherOwner(ctx context.Context, q *dbsqlc.Queries, orgID int64) error {
	owners, err := q.CountOrgOwners(ctx, int32(orgID))
	if err != nil {
		return err
	}
	if owners <= 1 {
		return ruleError("an organization must always have at least one owner")
	}
	return nil
}

func (o *orgServiceImpl) ListRoles(ctx context.Context, orgID int64) ([]schema.OrgRole, error) {
	rows, err := o.queries.ListOrgRoles(ctx, int32(orgID))
	if err != nil {
		return nil, fmt.Errorf("failed to list roles: %w", err)
	}
	out := make([]schema.OrgRole, 0, len(rows))
	for _, r := range rows {
		perms := r.Permissions
		if r.IsOwner {
			perms = permissionStrings(AllPermissions)
		}
		if perms == nil {
			perms = []string{}
		}
		out = append(out, schema.OrgRole{
			ID:                r.ID,
			OrgID:             r.OrgID,
			Key:               r.Key,
			Name:              r.Name,
			Description:       r.Description,
			IsPredefined:      r.IsPredefined,
			IsOwner:           r.IsOwner,
			Permissions:       perms,
			MemberCount:       r.MemberCount,
			CollaboratorCount: r.CollaboratorCount,
		})
	}
	return out, nil
}

// checkRolePermissions validates the permissions of a role being saved: they
// must exist, and the actor can only grant what they have themselves.
func checkRolePermissions(actor *OrgAccess, perms []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(perms))
	for _, p := range perms {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		if !IsPermission(p) {
			return nil, ruleError("%q is not a permission", p)
		}
		if !actor.Has(Permission(p)) {
			return nil, ruleError("you can't grant %s, which you don't have", p)
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, nil
}

var nonKeyChars = regexp.MustCompile(`[^a-z0-9]+`)

func roleKey(name string) string {
	key := strings.Trim(nonKeyChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if key == "" {
		key = "role"
	}
	return key
}

func (o *orgServiceImpl) CreateRole(ctx context.Context, actor *OrgAccess, req schema.SaveOrgRoleRequest) (*schema.OrgRole, error) {
	if !actor.Has(PermOrgManageRoles) {
		return nil, ErrForbidden
	}
	perms, err := checkRolePermissions(actor, req.Permissions)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	var roleID int32
	err = o.tx(ctx, func(q *dbsqlc.Queries) error {
		// Give the role a key no other role of the organization has
		base := roleKey(name)
		key := base
		for i := 2; ; i++ {
			if _, err := q.GetOrgRoleByKey(ctx, dbsqlc.GetOrgRoleByKeyParams{OrgID: int32(actor.OrgID), Key: key}); errors.Is(err, sql.ErrNoRows) {
				break
			} else if err != nil {
				return err
			}
			key = fmt.Sprintf("%s-%d", base, i)
		}
		role, err := q.CreateOrgRole(ctx, dbsqlc.CreateOrgRoleParams{
			OrgID: int32(actor.OrgID), Key: key, Name: name, Description: strings.TrimSpace(req.Description),
		})
		if err != nil {
			return err
		}
		roleID = role.ID
		if len(perms) > 0 {
			if err := q.AddOrgRolePermissions(ctx, dbsqlc.AddOrgRolePermissionsParams{RoleID: role.ID, Permissions: perms}); err != nil {
				return err
			}
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, actorID: actor.UserID,
			action: schema.AccessAuditRoleCreated, newValue: name + ": " + strings.Join(perms, ", "),
		})
	})
	if err != nil {
		return nil, err
	}
	roles, err := o.ListRoles(ctx, actor.OrgID)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		if r.ID == roleID {
			return &r, nil
		}
	}
	return nil, ErrNotFound
}

func (o *orgServiceImpl) UpdateRole(ctx context.Context, actor *OrgAccess, roleID int64, req schema.SaveOrgRoleRequest) error {
	if !actor.Has(PermOrgManageRoles) {
		return ErrForbidden
	}
	perms, err := checkRolePermissions(actor, req.Permissions)
	if err != nil {
		return err
	}
	return o.tx(ctx, func(q *dbsqlc.Queries) error {
		role, err := q.GetOrgRole(ctx, int32(roleID))
		if err != nil || int64(role.OrgID) != actor.OrgID {
			if err == nil || errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if role.IsOwner {
			return ruleError("the owner role always has every permission and can't be changed")
		}
		// A role's current permissions can only be changed by someone who has them all
		if _, err := grantableRole(ctx, q, actor.OrgID, roleID, actor.Has); err != nil {
			return err
		}
		old, err := grantsOf(ctx, q, false, role.ID)
		if err != nil {
			return err
		}
		if _, err := q.UpdateOrgRole(ctx, dbsqlc.UpdateOrgRoleParams{
			Name: strings.TrimSpace(req.Name), Description: strings.TrimSpace(req.Description), ID: role.ID,
		}); err != nil {
			return err
		}
		if err := q.ClearOrgRolePermissions(ctx, role.ID); err != nil {
			return err
		}
		if len(perms) > 0 {
			if err := q.AddOrgRolePermissions(ctx, dbsqlc.AddOrgRolePermissionsParams{RoleID: role.ID, Permissions: perms}); err != nil {
				return err
			}
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, actorID: actor.UserID, action: schema.AccessAuditRoleUpdated,
			oldValue: role.Name + ": " + strings.Join(old.list(), ", "),
			newValue: strings.TrimSpace(req.Name) + ": " + strings.Join(perms, ", "),
		})
	})
}

func (o *orgServiceImpl) DeleteRole(ctx context.Context, actor *OrgAccess, roleID int64) error {
	if !actor.Has(PermOrgManageRoles) {
		return ErrForbidden
	}
	return o.tx(ctx, func(q *dbsqlc.Queries) error {
		role, err := q.GetOrgRole(ctx, int32(roleID))
		if err != nil || int64(role.OrgID) != actor.OrgID {
			if err == nil || errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if role.IsPredefined {
			return ruleError("the predefined %s role can't be deleted", role.Name)
		}
		if _, err := grantableRole(ctx, q, actor.OrgID, roleID, actor.Has); err != nil {
			return err
		}
		assigned, err := q.CountRoleAssignments(ctx, role.ID)
		if err != nil {
			return err
		}
		if assigned > 0 {
			return ruleError("%s is still given to %d people; give them another role first", role.Name, assigned)
		}
		if _, err := q.DeleteOrgRole(ctx, role.ID); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: actor.OrgID, actorID: actor.UserID, action: schema.AccessAuditRoleDeleted, oldValue: role.Name,
		})
	})
}

func (o *orgServiceImpl) ListAudit(ctx context.Context, orgID int64, page, pageSize int) ([]schema.AccessAuditEntry, int64, error) {
	page, pageSize = auditPage(page, pageSize)
	rows, err := o.queries.ListOrgAccessAudit(ctx, dbsqlc.ListOrgAccessAuditParams{
		OrgID:  sql.NullInt32{Int32: int32(orgID), Valid: true},
		Limit:  int32(pageSize),
		Offset: int32((page - 1) * pageSize),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list the access audit log: %w", err)
	}
	total, err := o.queries.CountOrgAccessAudit(ctx, sql.NullInt32{Int32: int32(orgID), Valid: true})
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
