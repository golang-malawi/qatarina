import { useOrgAccessQuery } from "@/services/OrgsService";
import type { Permission } from "@/services/ProjectAccessService";

/** What the signed-in user may do in an organization. Nothing until it has loaded. */
export function useOrgAccess(orgId: string | number) {
  const { data, isLoading, isError } = useOrgAccessQuery(orgId, { enabled: Number(orgId) > 0 });
  const permissions = new Set(data?.permissions ?? []);
  return {
    access: data,
    isLoading,
    isError,
    isPersonal: data?.is_personal === true,
    isOwner: data?.is_owner === true,
    isMember: data?.is_member === true,
    isSuperAdmin: data?.is_super_admin === true,
    role: data?.role ?? "",
    can: (permission: Permission) => permissions.has(permission),
  };
}
