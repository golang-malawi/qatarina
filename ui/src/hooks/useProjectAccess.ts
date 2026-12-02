import { useProjectAccessQuery } from "@/services/ProjectAccessService";

/**
 * What the signed-in user may do on a project, for showing only the actions
 * that will succeed. Everything is false until the access has loaded; the API
 * enforces the same rules either way.
 */
export function useProjectAccess(projectId: string | number) {
  const projectID = Number(projectId);
  const { data, isLoading, isError } = useProjectAccessQuery(projectID);
  return {
    access: data,
    isLoading,
    isError,
    role: data?.role ?? "",
    isMember: data?.is_member === true,
    isOwner: data?.is_owner === true,
    isSuperAdmin: data?.is_super_admin === true,
    isPublic: data?.is_public !== false,
    canView: data?.can_view === true,
    canEdit: data?.can_edit === true,
    canAdmin: data?.can_admin === true,
    canTransferOwnership: data?.can_transfer_ownership === true,
  };
}
