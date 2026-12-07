import { useProjectAccessQuery, type Permission } from "@/services/ProjectAccessService";

/**
 * What the signed-in user may do on a project, for showing only the actions
 * that will succeed. Nothing is allowed until the access has loaded; the API
 * enforces the same rules either way.
 */
export function useProjectAccess(projectId: string | number) {
  const projectID = Number(projectId);
  const { data, isLoading, isError } = useProjectAccessQuery(projectID);
  const permissions = new Set(data?.permissions ?? []);
  return {
    access: data,
    isLoading,
    isError,
    orgId: data?.org_id,
    orgName: data?.org_name ?? "",
    isPersonalOrg: data?.is_personal_org === true,
    orgRole: data?.org_role ?? "",
    collaboratorRole: data?.collaborator_role ?? "",
    isSuperAdmin: data?.is_super_admin === true,
    isPublic: data?.is_public !== false,
    canView: data?.can_view === true,
    /** Whether the user's roles grant this permission on the project. */
    can: (permission: Permission) => permissions.has(permission),
  };
}
