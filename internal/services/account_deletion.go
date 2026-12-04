package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/schema"
)

// Deleting an account must leave every project and organization with someone
// who can manage it:
//   - An organization where the user is the only owner: deleting your own
//     account is blocked, whether it is a team with other members (until
//     another member is made an owner) or a team with nobody else in it
//     (until it gets another owner or is deleted). The user's personal
//     organization is the one exception while nobody else is in it; see the
//     projects rule below. A super admin deleting someone else picks the new
//     owner from its members, or becomes the owner of an organization with
//     nobody else.
//   - Projects in the user's personal organization while nobody else is in
//     it: deleting your own account is blocked while one has collaborators;
//     the others are kept as inactive projects, or deleted if asked. A super
//     admin deleting someone else keeps them all and becomes the personal
//     organization's owner.
//
// Memberships and collaborations end but are kept for history.

func (s *accessServiceImpl) AccountDeletionCheck(ctx context.Context, userID int64) (*schema.AccountDeletionCheck, error) {
	return accountDeletionCheck(ctx, s.queries, userID)
}

func accountDeletionCheck(ctx context.Context, q *dbsqlc.Queries, userID int64) (*schema.AccountDeletionCheck, error) {
	projects, err := q.ListPersonalProjectsForDeletion(ctx, int32(userID))
	if err != nil {
		return nil, fmt.Errorf("failed to list personal projects: %w", err)
	}
	orgs, err := q.ListOrgsWhereLastOwner(ctx, int32(userID))
	if err != nil {
		return nil, fmt.Errorf("failed to list organizations: %w", err)
	}
	check := &schema.AccountDeletionCheck{
		PersonalProjects: make([]schema.PersonalProjectForDeletion, 0, len(projects)),
		Orgs:             make([]schema.OrgForDeletion, 0, len(orgs)),
	}
	for _, p := range projects {
		check.PersonalProjects = append(check.PersonalProjects, schema.PersonalProjectForDeletion{
			ProjectID:         p.ID,
			Title:             p.Title,
			CollaboratorCount: p.CollaboratorCount,
		})
	}
	for _, o := range orgs {
		members, err := q.ListOrgMembers(ctx, o.ID)
		if err != nil {
			return nil, err
		}
		candidates := make([]schema.OrgMember, 0)
		for _, m := range members {
			if m.UserID != int32(userID) && !m.UserDeleted {
				candidates = append(candidates, schema.NewOrgMember(m))
			}
		}
		check.Orgs = append(check.Orgs, schema.OrgForDeletion{
			OrgID:              o.ID,
			Name:               o.Name,
			OtherMemberCount:   o.OtherMemberCount,
			CandidateNewOwners: candidates,
		})
	}
	return check, nil
}

func (s *accessServiceImpl) DeleteUser(ctx context.Context, actorID, userID int64, request *schema.DeleteUserRequest) error {
	if request == nil {
		request = &schema.DeleteUserRequest{}
	}
	selfDeletion := actorID == userID
	if !selfDeletion {
		isSuperAdmin, err := s.isSuperAdmin(ctx, actorID)
		if err != nil {
			return err
		}
		if !isSuperAdmin {
			return ErrForbidden
		}
	}
	deleteProject := map[int64]bool{}
	for _, d := range request.Projects {
		deleteProject[d.ProjectID] = d.DeleteProject
	}
	newOwner := map[int64]int64{}
	for _, d := range request.Orgs {
		newOwner[d.OrgID] = d.NewOwnerID
	}
	reason := strings.TrimSpace(request.Reason)
	if reason == "" {
		reason = "account deleted"
	}

	return inTx(ctx, s.db, s.queries, s.logger, func(q *dbsqlc.Queries) error {
		check, err := accountDeletionCheck(ctx, q, userID)
		if err != nil {
			return err
		}

		// 0 when the user has no personal organization
		personalOrgID, err := q.GetPersonalOrgID(ctx, int32(userID))
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			personalOrgID = 0
		}

		for _, o := range check.Orgs {
			orgID := int64(o.OrgID)
			if selfDeletion {
				switch {
				case o.OtherMemberCount > 0:
					return ruleError("you are the only owner of %s; make another member an owner before deleting your account", o.Name)
				case o.OrgID == personalOrgID:
					// Nobody else is in their personal organization; its projects
					// are settled below and a super admin can still manage it
					continue
				default:
					// A team must not be left without an owner, even an empty one
					return ruleError("you are the only owner of %s; add another owner, or delete the organization (it must have no projects), before deleting your account", o.Name)
				}
			}
			ownerID := newOwner[orgID]
			if o.OtherMemberCount > 0 {
				if ownerID == 0 {
					return ruleError("choose a new owner for %s from its members", o.Name)
				}
				if ownerID == userID || !isCandidate(o.CandidateNewOwners, ownerID) {
					return ruleError("the new owner of %s must be one of its other members", o.Name)
				}
			} else {
				// No other member: the super admin becomes the owner
				ownerID = actorID
			}
			if err := makeOwner(ctx, q, orgID, actorID, ownerID, reason); err != nil {
				return err
			}
		}

		// A personal organization with other members was settled with the
		// organizations above
		handled := map[int32]bool{}
		for _, o := range check.Orgs {
			handled[o.OrgID] = true
		}
		if len(check.PersonalProjects) > 0 {
			for _, p := range check.PersonalProjects {
				if !selfDeletion {
					continue
				}
				if p.CollaboratorCount > 0 {
					return ruleError("%s has collaborators; move it to a team organization or remove them before deleting your account", p.Title)
				}
				if deleteProject[int64(p.ProjectID)] {
					if _, err := q.DeleteProject(ctx, p.ProjectID); err != nil {
						return fmt.Errorf("failed to delete project %d: %w", p.ProjectID, err)
					}
					continue
				}
				// Keeping a project is the default: it becomes inactive
				if _, err := q.ArchiveProject(ctx, p.ProjectID); err != nil {
					return fmt.Errorf("failed to archive project %d: %w", p.ProjectID, err)
				}
			}
			if !selfDeletion && !handled[personalOrgID] {
				// The projects outlive the person: the super admin looks after them
				if err := makeOwner(ctx, q, int64(personalOrgID), actorID, actorID, reason); err != nil {
					return err
				}
			}
		}

		// End every membership and collaboration, keeping the rows for history
		memberships, err := q.ListOrgMembershipsForUser(ctx, int32(userID))
		if err != nil {
			return err
		}
		for _, m := range memberships {
			if _, err := q.RemoveOrgMember(ctx, dbsqlc.RemoveOrgMemberParams{OrgID: m.OrgID, UserID: int32(userID)}); err != nil {
				return err
			}
			if err := audit(ctx, q, auditEntry{
				orgID: int64(m.OrgID), actorID: actorID, targetID: userID,
				action: schema.AccessAuditMemberRemoved, oldValue: m.RoleName, reason: reason,
			}); err != nil {
				return err
			}
		}
		collaborations, err := q.ListCollaborationsForUser(ctx, int32(userID))
		if err != nil {
			return err
		}
		for _, projectID := range collaborations {
			if _, err := q.RemoveProjectCollaborator(ctx, dbsqlc.RemoveProjectCollaboratorParams{
				ProjectID: projectID, UserID: int32(userID),
			}); err != nil {
				return err
			}
			if err := audit(ctx, q, auditEntry{
				projectID: int64(projectID), actorID: actorID, targetID: userID,
				action: schema.AccessAuditCollaboratorRemoved, reason: reason,
			}); err != nil {
				return err
			}
		}
		if err := q.DeactivateUserTesters(ctx, int32(userID)); err != nil {
			return err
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

func isCandidate(members []schema.OrgMember, userID int64) bool {
	for _, m := range members {
		if int64(m.UserID) == userID {
			return true
		}
	}
	return false
}

// makeOwner gives a user the organization's owner role, adding them as a
// member when they aren't one.
func makeOwner(ctx context.Context, q *dbsqlc.Queries, orgID, actorID, userID int64, reason string) error {
	owner, err := q.GetOrgRoleByKey(ctx, dbsqlc.GetOrgRoleByKeyParams{OrgID: int32(orgID), Key: RoleKeyOwner})
	if err != nil {
		return fmt.Errorf("failed to find the owner role: %w", err)
	}
	member, err := q.GetActiveOrgMember(ctx, dbsqlc.GetActiveOrgMemberParams{OrgID: int32(orgID), UserID: int32(userID)})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if member.IsOwner {
			return nil
		}
		if _, err := q.UpdateOrgMemberRole(ctx, dbsqlc.UpdateOrgMemberRoleParams{
			RoleID: owner.ID, OrgID: int32(orgID), UserID: int32(userID),
		}); err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{
			orgID: orgID, actorID: actorID, targetID: userID,
			action: schema.AccessAuditRoleChanged, oldValue: member.RoleName, newValue: owner.Name, reason: reason,
		})
	}
	if _, err := q.AddOrgMember(ctx, dbsqlc.AddOrgMemberParams{
		OrgID: int32(orgID), UserID: int32(userID), RoleID: owner.ID, AddedByID: nullInt32(actorID),
	}); err != nil {
		return err
	}
	return audit(ctx, q, auditEntry{
		orgID: orgID, actorID: actorID, targetID: userID,
		action: schema.AccessAuditMemberAdded, newValue: owner.Name, reason: reason,
	})
}