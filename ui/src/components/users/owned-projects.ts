import type { components } from "@/lib/api/v1";
import type { OwnedProject } from "@/services/ProjectAccessService";

export type OwnedProjectDecision = components["schemas"]["schema.OwnedProjectDecision"];

/** Whether an account deletion can go ahead with these decisions. */
export function ownedProjectsReady(
  projects: OwnedProject[],
  selfDeletion: boolean,
  decisions: Record<number, OwnedProjectDecision>,
): boolean {
  return projects.every((p) => {
    // Your own shared projects must be transferred first
    if (selfDeletion) return (p.other_member_count ?? 0) === 0;
    // With no other admin, the super admin becomes the owner
    if ((p.candidate_new_owners ?? []).length === 0) return true;
    return !!decisions[p.project_id!]?.new_owner_id;
  });
}
