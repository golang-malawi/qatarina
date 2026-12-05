import type { components } from "@/lib/api/v1";
import type { AccountDeletionCheck } from "@/services/ProjectAccessService";

export type DeleteUserRequest = components["schemas"]["schema.DeleteUserRequest"];

/** What the person chose for each project and organization in the dialog. */
export type DeletionDecisions = {
  /** Projects to delete instead of keeping as inactive */
  deleteProjects: Record<number, boolean>;
  /** The new owner chosen for each team organization */
  newOwners: Record<number, number>;
};

export const noDecisions: DeletionDecisions = { deleteProjects: {}, newOwners: {} };

/** Whether an account deletion can go ahead with these decisions. */
export function deletionReady(
  check: AccountDeletionCheck | undefined,
  selfDeletion: boolean,
  decisions: DeletionDecisions,
): boolean {
  if (!check) return true;
  if (selfDeletion) {
    // Your own shared projects and teams must be handed over first
    return (
      check.personal_projects.every((p) => p.collaborator_count === 0) &&
      check.orgs.every((o) => o.other_member_count === 0)
    );
  }
  // A super admin picks a new owner for teams that have other members
  return check.orgs.every((o) => o.other_member_count === 0 || !!decisions.newOwners[o.org_id]);
}

export function deletionRequest(decisions: DeletionDecisions): DeleteUserRequest {
  return {
    projects: Object.entries(decisions.deleteProjects)
      .filter(([, del]) => del)
      .map(([id]) => ({ project_id: Number(id), delete_project: true })),
    orgs: Object.entries(decisions.newOwners).map(([id, owner]) => ({ org_id: Number(id), new_owner_id: owner })),
  };
}
