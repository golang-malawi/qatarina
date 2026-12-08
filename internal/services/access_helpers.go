package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
)

// inTx runs fn in a transaction. Rule, not-found and forbidden errors are the
// caller's to report; anything else is logged.
func inTx(ctx context.Context, db *sql.DB, queries *dbsqlc.Queries, logger logging.Logger, fn func(q *dbsqlc.Queries) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := fn(queries.WithTx(tx)); err != nil {
		var ruleErr *AccessRuleError
		if !errors.As(err, &ruleErr) && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrForbidden) {
			logger.Error(accessModule, "failed to change access", "error", err)
		}
		return err
	}
	return tx.Commit()
}

// auditEntry is one change to access. A zero ID means none.
type auditEntry struct {
	orgID, projectID, actorID, targetID int64
	action                              string
	oldValue, newValue, reason          string
}

func audit(ctx context.Context, q *dbsqlc.Queries, e auditEntry) error {
	return q.InsertAccessAudit(ctx, dbsqlc.InsertAccessAuditParams{
		OrgID:        nullInt32(e.orgID),
		ProjectID:    nullInt32(e.projectID),
		ActorUserID:  nullInt32(e.actorID),
		TargetUserID: nullInt32(e.targetID),
		Action:       e.action,
		OldValue:     nullString(e.oldValue),
		NewValue:     nullString(e.newValue),
		Reason:       nullString(e.reason),
	})
}

func auditEntryResponse(id int64, orgID, projectID, actorID, targetID sql.NullInt32, action string,
	oldValue, newValue, reason sql.NullString, createdAt time.Time, actorName, targetName string) schema.AccessAuditEntry {
	return schema.AccessAuditEntry{
		ID:           id,
		OrgID:        orgID.Int32,
		ProjectID:    projectID.Int32,
		ActorUserID:  actorID.Int32,
		ActorName:    actorName,
		TargetUserID: targetID.Int32,
		TargetName:   targetName,
		Action:       action,
		OldValue:     oldValue.String,
		NewValue:     newValue.String,
		Reason:       reason.String,
		CreatedAt:    createdAt,
	}
}

func auditPage(page, pageSize int) (int, int) {
	return max(page, 1), min(max(pageSize, 1), 100)
}

// createOrgWithOwner creates an organization with the predefined roles and
// makes its creator the owner.
func createOrgWithOwner(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.CreateOrgWithKindParams) (int64, error) {
	orgID, err := q.CreateOrgWithKind(ctx, params)
	if err != nil {
		return 0, err
	}
	roles, err := seedOrgRoles(ctx, q, int64(orgID))
	if err != nil {
		return 0, err
	}
	if _, err := q.AddOrgMember(ctx, dbsqlc.AddOrgMemberParams{
		OrgID:  orgID,
		UserID: params.CreatedByID,
		RoleID: roles[RoleKeyOwner],
	}); err != nil {
		return 0, err
	}
	if err := audit(ctx, q, auditEntry{
		orgID: int64(orgID), actorID: int64(params.CreatedByID), targetID: int64(params.CreatedByID),
		action: schema.AccessAuditMemberAdded, newValue: "Owner", reason: "organization created",
	}); err != nil {
		return 0, err
	}
	return int64(orgID), nil
}

// seedOrgRoles gives a new organization the predefined roles, returning their IDs by key.
func seedOrgRoles(ctx context.Context, q *dbsqlc.Queries, orgID int64) (map[string]int32, error) {
	ids := make(map[string]int32, len(predefinedRoles))
	for _, r := range predefinedRoles {
		role, err := q.CreateOrgRole(ctx, dbsqlc.CreateOrgRoleParams{
			OrgID:        int32(orgID),
			Key:          r.key,
			Name:         r.name,
			Description:  r.description,
			IsPredefined: true,
			IsOwner:      r.key == RoleKeyOwner,
		})
		if err != nil {
			return nil, err
		}
		if len(r.permissions) > 0 {
			if err := q.AddOrgRolePermissions(ctx, dbsqlc.AddOrgRolePermissionsParams{
				RoleID:      role.ID,
				Permissions: permissionStrings(r.permissions),
			}); err != nil {
				return nil, err
			}
		}
		ids[r.key] = role.ID
	}
	return ids, nil
}

func nullInt32(v int64) sql.NullInt32 {
	return sql.NullInt32{Int32: int32(v), Valid: v != 0}
}

func nullString(v string) sql.NullString {
	v = strings.TrimSpace(v)
	return sql.NullString{String: v, Valid: v != ""}
}
