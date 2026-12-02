package schema

import (
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
)

// ProjectRole is what a member is allowed to do on a project. It is separate
// from a tester's role (lead, engineer, client, ...), which describes their job.
type ProjectRole string

const (
	ProjectRoleAdmin  ProjectRole = "admin"
	ProjectRoleEditor ProjectRole = "editor"
	ProjectRoleViewer ProjectRole = "viewer"
)

func (r ProjectRole) Valid() bool {
	switch r {
	case ProjectRoleAdmin, ProjectRoleEditor, ProjectRoleViewer:
		return true
	}
	return false
}

// Actions recorded in the project access audit log
const (
	AccessAuditMemberAdded          = "member_added"
	AccessAuditMemberRemoved        = "member_removed"
	AccessAuditRoleChanged          = "role_changed"
	AccessAuditOwnershipTransferred = "ownership_transferred"
	AccessAuditVisibilityChanged    = "visibility_changed"
)

type ProjectMember struct {
	ID          int32     `json:"id"`
	ProjectID   int32     `json:"project_id"`
	UserID      int32     `json:"user_id"`
	Role        string    `json:"role"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	IsOwner     bool      `json:"is_owner"`
	UserDeleted bool      `json:"user_deleted"`
	AddedByID   int32     `json:"added_by_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func NewProjectMember(row dbsqlc.ListProjectMembersRow) ProjectMember {
	return ProjectMember{
		ID:          row.ID,
		ProjectID:   row.ProjectID,
		UserID:      row.UserID,
		Role:        row.Role,
		DisplayName: row.DisplayName,
		Email:       row.Email,
		IsOwner:     row.IsOwner,
		UserDeleted: row.UserDeleted,
		AddedByID:   row.AddedByID.Int32,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

type ProjectMemberListResponse struct {
	Members []ProjectMember `json:"members"`
}

type AddProjectMemberRequest struct {
	UserID int64  `json:"user_id" validate:"required"`
	Role   string `json:"role" validate:"required,oneof=admin editor viewer"`
}

type UpdateProjectMemberRoleRequest struct {
	Role   string `json:"role" validate:"required,oneof=admin editor viewer"`
	Reason string `json:"reason,omitempty" validate:"max=500"`
}

type RemoveProjectMemberRequest struct {
	Reason string `json:"reason,omitempty" validate:"max=500"`
}

type TransferProjectOwnershipRequest struct {
	NewOwnerID int64  `json:"new_owner_id" validate:"required"`
	Reason     string `json:"reason,omitempty" validate:"max=500"`
}

type UpdateProjectVisibilityRequest struct {
	IsPublic *bool  `json:"is_public" validate:"required"`
	Reason   string `json:"reason,omitempty" validate:"max=500"`
}

// ProjectAccessResponse tells the signed-in user what they may do on a project,
// so the UI can show only the actions that will succeed.
type ProjectAccessResponse struct {
	ProjectID            int32  `json:"project_id"`
	Role                 string `json:"role"`
	IsMember             bool   `json:"is_member"`
	IsOwner              bool   `json:"is_owner"`
	IsSuperAdmin         bool   `json:"is_super_admin"`
	IsPublic             bool   `json:"is_public"`
	CanView              bool   `json:"can_view"`
	CanEdit              bool   `json:"can_edit"`
	CanAdmin             bool   `json:"can_admin"`
	CanTransferOwnership bool   `json:"can_transfer_ownership"`
}

type ProjectAccessAuditEntry struct {
	ID           int64     `json:"id"`
	ProjectID    int32     `json:"project_id"`
	ActorUserID  int32     `json:"actor_user_id,omitempty"`
	ActorName    string    `json:"actor_name"`
	TargetUserID int32     `json:"target_user_id,omitempty"`
	TargetName   string    `json:"target_name"`
	Action       string    `json:"action"`
	OldValue     string    `json:"old_value,omitempty"`
	NewValue     string    `json:"new_value,omitempty"`
	Reason       string    `json:"reason,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

func NewProjectAccessAuditEntry(row dbsqlc.ListProjectAccessAuditRow) ProjectAccessAuditEntry {
	return ProjectAccessAuditEntry{
		ID:           row.ID,
		ProjectID:    row.ProjectID,
		ActorUserID:  row.ActorUserID.Int32,
		ActorName:    row.ActorName,
		TargetUserID: row.TargetUserID.Int32,
		TargetName:   row.TargetName,
		Action:       row.Action,
		OldValue:     row.OldValue.String,
		NewValue:     row.NewValue.String,
		Reason:       row.Reason.String,
		CreatedAt:    row.CreatedAt,
	}
}

type ProjectAccessAuditListResponse struct {
	Entries    []ProjectAccessAuditEntry `json:"entries"`
	Pagination Pagination                `json:"pagination"`
}

// OwnedProject is a project that blocks or changes how its owner's account is
// deleted, with the admins who could take it over.
type OwnedProject struct {
	ProjectID          int32           `json:"project_id"`
	Title              string          `json:"title"`
	OtherMemberCount   int64           `json:"other_member_count"`
	CandidateNewOwners []ProjectMember `json:"candidate_new_owners"`
}

type OwnedProjectListResponse struct {
	Projects []OwnedProject `json:"projects"`
}

// OwnedProjectDecision says what happens to one owned project when its owner's
// account is deleted.
type OwnedProjectDecision struct {
	ProjectID int64 `json:"project_id" validate:"required"`
	// An existing admin of the project to become its owner. Only a super
	// admin deleting someone else's account sets this.
	NewOwnerID int64 `json:"new_owner_id,omitempty"`
	// For a project where the owner is the only member: delete it instead of
	// keeping it as an inactive project.
	DeleteProject bool `json:"delete_project,omitempty"`
}

type DeleteUserRequest struct {
	Projects []OwnedProjectDecision `json:"projects,omitempty" validate:"omitempty,dive"`
	Reason   string                 `json:"reason,omitempty" validate:"max=500"`
}
