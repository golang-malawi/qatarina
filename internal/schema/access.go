package schema

import (
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
)

// Actions recorded in the access audit log
const (
	AccessAuditMemberAdded             = "member_added"
	AccessAuditMemberRemoved           = "member_removed"
	AccessAuditRoleChanged             = "role_changed"
	AccessAuditVisibilityChanged       = "visibility_changed"
	AccessAuditCollaboratorAdded       = "collaborator_added"
	AccessAuditCollaboratorRemoved     = "collaborator_removed"
	AccessAuditCollaboratorRoleChanged = "collaborator_role_changed"
	AccessAuditProjectTransferred      = "project_transferred"
	AccessAuditRoleCreated             = "role_created"
	AccessAuditRoleUpdated             = "role_updated"
	AccessAuditRoleDeleted             = "role_deleted"
)

// PermissionInfo is one permission a role can grant.
type PermissionInfo struct {
	Key         string `json:"key" validate:"required"`
	Description string `json:"description" validate:"required"`
}

type PermissionListResponse struct {
	Permissions []PermissionInfo `json:"permissions" validate:"required"`
}

// ProjectAccessResponse tells the signed-in user what they may do on a
// project, so clients only offer actions that will succeed.
type ProjectAccessResponse struct {
	ProjectID     int32  `json:"project_id" validate:"required"`
	OrgID         int32  `json:"org_id" validate:"required"`
	OrgName       string `json:"org_name" validate:"required"`
	IsPersonalOrg bool   `json:"is_personal_org" validate:"required"`
	IsPublic      bool   `json:"is_public" validate:"required"`
	IsSuperAdmin  bool   `json:"is_super_admin" validate:"required"`
	// The user's role in the project's organization; empty when not a member
	OrgRole string `json:"org_role"`
	// The user's role as a collaborator on the project; empty when not one
	CollaboratorRole string `json:"collaborator_role"`
	CanView          bool   `json:"can_view" validate:"required"`
	// Everything the user may do on the project
	Permissions []string `json:"permissions" validate:"required"`
}

// OrgAccessResponse tells the signed-in user what they may do in an organization.
type OrgAccessResponse struct {
	OrgID        int32    `json:"org_id" validate:"required"`
	IsPersonal   bool     `json:"is_personal" validate:"required"`
	IsMember     bool     `json:"is_member" validate:"required"`
	IsOwner      bool     `json:"is_owner" validate:"required"`
	IsSuperAdmin bool     `json:"is_super_admin" validate:"required"`
	Role         string   `json:"role"`
	Permissions  []string `json:"permissions" validate:"required"`
}

// OrgRole is a role of an organization: a named set of permissions.
type OrgRole struct {
	ID          int32  `json:"id" validate:"required"`
	OrgID       int32  `json:"org_id" validate:"required"`
	Key         string `json:"key" validate:"required"`
	Name        string `json:"name" validate:"required"`
	Description string `json:"description"`
	// One of owner, admin, editor and viewer; they can be edited but not deleted
	IsPredefined bool `json:"is_predefined" validate:"required"`
	// The owner role always has every permission and can't be edited
	IsOwner           bool     `json:"is_owner" validate:"required"`
	Permissions       []string `json:"permissions" validate:"required"`
	MemberCount       int64    `json:"member_count" validate:"required"`
	CollaboratorCount int64    `json:"collaborator_count" validate:"required"`
}

type OrgRoleListResponse struct {
	Roles []OrgRole `json:"roles" validate:"required"`
}

type SaveOrgRoleRequest struct {
	Name        string   `json:"name" validate:"required,max=60"`
	Description string   `json:"description,omitempty" validate:"max=500"`
	Permissions []string `json:"permissions" validate:"dive,required"`
}

// OrgMember is a member of an organization.
type OrgMember struct {
	ID          int32     `json:"id" validate:"required"`
	OrgID       int32     `json:"org_id" validate:"required"`
	UserID      int32     `json:"user_id" validate:"required"`
	RoleID      int32     `json:"role_id" validate:"required"`
	RoleName    string    `json:"role_name" validate:"required"`
	IsOwner     bool      `json:"is_owner" validate:"required"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	UserDeleted bool      `json:"user_deleted"`
	CreatedAt   time.Time `json:"created_at"`
}

func NewOrgMember(row dbsqlc.ListOrgMembersRow) OrgMember {
	return OrgMember{
		ID:          row.ID,
		OrgID:       row.OrgID,
		UserID:      row.UserID,
		RoleID:      row.RoleID,
		RoleName:    row.RoleName,
		IsOwner:     row.IsOwner,
		DisplayName: row.DisplayName,
		Email:       row.Email,
		UserDeleted: row.UserDeleted,
		CreatedAt:   row.CreatedAt,
	}
}

type OrgMemberListResponse struct {
	Members []OrgMember `json:"members" validate:"required"`
}

type AddMemberRequest struct {
	UserID int64 `json:"user_id" validate:"required"`
	RoleID int64 `json:"role_id" validate:"required"`
}

type ChangeRoleRequest struct {
	RoleID int64  `json:"role_id" validate:"required"`
	Reason string `json:"reason,omitempty" validate:"max=500"`
}

type RemoveMemberRequest struct {
	Reason string `json:"reason,omitempty" validate:"max=500"`
}

// ProjectCollaborator has access to one project with one of its organization's roles.
type ProjectCollaborator struct {
	ID          int32     `json:"id" validate:"required"`
	ProjectID   int32     `json:"project_id" validate:"required"`
	UserID      int32     `json:"user_id" validate:"required"`
	RoleID      int32     `json:"role_id" validate:"required"`
	RoleName    string    `json:"role_name" validate:"required"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	UserDeleted bool      `json:"user_deleted"`
	AddedByID   int32     `json:"added_by_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func NewProjectCollaborator(row dbsqlc.ListProjectCollaboratorsRow) ProjectCollaborator {
	return ProjectCollaborator{
		ID:          row.ID,
		ProjectID:   row.ProjectID,
		UserID:      row.UserID,
		RoleID:      row.RoleID,
		RoleName:    row.RoleName,
		DisplayName: row.DisplayName,
		Email:       row.Email,
		UserDeleted: row.UserDeleted,
		AddedByID:   row.AddedByID.Int32,
		CreatedAt:   row.CreatedAt,
	}
}

type ProjectCollaboratorListResponse struct {
	Collaborators []ProjectCollaborator `json:"collaborators" validate:"required"`
}

type UpdateProjectVisibilityRequest struct {
	IsPublic *bool  `json:"is_public" validate:"required"`
	Reason   string `json:"reason,omitempty" validate:"max=500"`
}

type TransferProjectRequest struct {
	OrgID  int64  `json:"org_id" validate:"required"`
	Reason string `json:"reason,omitempty" validate:"max=500"`
}

type AccessAuditEntry struct {
	ID           int64     `json:"id" validate:"required"`
	OrgID        int32     `json:"org_id,omitempty"`
	ProjectID    int32     `json:"project_id,omitempty"`
	ActorUserID  int32     `json:"actor_user_id,omitempty"`
	ActorName    string    `json:"actor_name"`
	TargetUserID int32     `json:"target_user_id,omitempty"`
	TargetName   string    `json:"target_name"`
	Action       string    `json:"action" validate:"required"`
	OldValue     string    `json:"old_value,omitempty"`
	NewValue     string    `json:"new_value,omitempty"`
	Reason       string    `json:"reason,omitempty"`
	CreatedAt    time.Time `json:"created_at" validate:"required"`
}

type AccessAuditListResponse struct {
	Entries    []AccessAuditEntry `json:"entries" validate:"required"`
	Pagination Pagination         `json:"pagination" validate:"required"`
}

// PersonalProjectForDeletion is a project in the personal organization of a
// user whose account is being deleted.
type PersonalProjectForDeletion struct {
	ProjectID         int32  `json:"project_id" validate:"required"`
	Title             string `json:"title" validate:"required"`
	CollaboratorCount int64  `json:"collaborator_count" validate:"required"`
}

// OrgForDeletion is a team organization where the user being deleted is the
// only owner, with the members who could take over.
type OrgForDeletion struct {
	OrgID              int32       `json:"org_id" validate:"required"`
	Name               string      `json:"name" validate:"required"`
	OtherMemberCount   int64       `json:"other_member_count" validate:"required"`
	CandidateNewOwners []OrgMember `json:"candidate_new_owners" validate:"required"`
}

// AccountDeletionCheck lists what must be settled before an account is deleted.
type AccountDeletionCheck struct {
	PersonalProjects []PersonalProjectForDeletion `json:"personal_projects" validate:"required"`
	Orgs             []OrgForDeletion             `json:"orgs" validate:"required"`
}

type ProjectDeletionDecision struct {
	ProjectID int64 `json:"project_id" validate:"required"`
	// Delete the project instead of keeping it as an inactive project
	DeleteProject bool `json:"delete_project,omitempty"`
}

type OrgDeletionDecision struct {
	OrgID int64 `json:"org_id" validate:"required"`
	// A member to become the owner. Only a super admin deleting someone
	// else's account sets this.
	NewOwnerID int64 `json:"new_owner_id,omitempty"`
}

type DeleteUserRequest struct {
	Projects []ProjectDeletionDecision `json:"projects,omitempty" validate:"omitempty,dive"`
	Orgs     []OrgDeletionDecision     `json:"orgs,omitempty" validate:"omitempty,dive"`
	Reason   string                    `json:"reason,omitempty" validate:"max=500"`
}
