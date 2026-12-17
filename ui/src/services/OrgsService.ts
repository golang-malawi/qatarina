import { apiClient } from "@/lib/api/query";
import $api from "@/lib/api/query";
import type { components } from "@/lib/api/v1";
import { getStoredUser } from "@/context/UserStorage";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

type Schemas = components["schemas"];
export type Org = Schemas["schema.Org"];
export type CreateOrgRequest = Schemas["schema.CreateOrgRequest"];
export type UpdateOrgRequest = Schemas["schema.UpdateOrgRequest"];
export type OrgListResponse = Schemas["schema.OrgListResponse"];
export type OrgMember = Schemas["schema.OrgMember"];
export type OrgRole = Schemas["schema.OrgRole"];
export type OrgAccess = Schemas["schema.OrgAccessResponse"];
export type SaveOrgRoleRequest = Schemas["schema.SaveOrgRoleRequest"];

export function useCreateOrgMutation() {
  return $api.useMutation("post", "/v1/orgs");
}

export async function createOrg(data: CreateOrgRequest) {
  return apiClient.request("post", "/v1/orgs", { body: data });
}

/** The signed-in user's organizations, personal one first (every one for super admins). */
export function useOrgsQuery(userId?: number) {
  const accountId = userId ?? getStoredUser()?.user_id ?? "anonymous";
  return useQuery({
    queryKey: ["get", "/v1/orgs", "user", accountId],
    queryFn: async () => {
      const response = await apiClient.GET("/v1/orgs");
      if (response.error) throw response.error;
      if (!response.data) throw new Error("Organization response was empty");
      return response.data;
    },
  });
}

export function useGetOrgQuery(id: string | number) {
  return $api.useQuery("get", "/v1/orgs/{orgID}", {
    params: { path: { orgID: Number(id) } },
  });
}

/** What the signed-in user may do in an organization. */
export function useOrgAccessQuery(id: string | number, options?: { enabled?: boolean }) {
  return $api.useQuery(
    "get",
    "/v1/orgs/{orgID}/access",
    { params: { path: { orgID: Number(id) } } },
    options,
  );
}

export function useOrgProjectsQuery(id: string | number) {
  return $api.useQuery("get", "/v1/orgs/{orgID}/projects", {
    params: { path: { orgID: Number(id) } },
  });
}

export function useOrgMembersQuery(id: string | number, options?: { enabled?: boolean }) {
  return $api.useQuery(
    "get",
    "/v1/orgs/{orgID}/members",
    { params: { path: { orgID: Number(id) } } },
    options,
  );
}

export function useAddOrgMemberMutation() {
  return $api.useMutation("post", "/v1/orgs/{orgID}/members");
}

export function useUpdateOrgMemberRoleMutation() {
  return $api.useMutation("put", "/v1/orgs/{orgID}/members/{userID}");
}

export function useRemoveOrgMemberMutation() {
  return $api.useMutation("delete", "/v1/orgs/{orgID}/members/{userID}");
}

export function useOrgRolesQuery(id: string | number, options?: { enabled?: boolean }) {
  return $api.useQuery(
    "get",
    "/v1/orgs/{orgID}/roles",
    { params: { path: { orgID: Number(id) } } },
    options,
  );
}

export function useCreateOrgRoleMutation() {
  return $api.useMutation("post", "/v1/orgs/{orgID}/roles");
}

export function useUpdateOrgRoleMutation() {
  return $api.useMutation("put", "/v1/orgs/{orgID}/roles/{roleID}");
}

export function useDeleteOrgRoleMutation() {
  return $api.useMutation("delete", "/v1/orgs/{orgID}/roles/{roleID}");
}

export function useOrgAccessAuditQuery(
  id: string | number,
  page: number,
  pageSize: number,
  options?: { enabled?: boolean },
) {
  return $api.useQuery(
    "get",
    "/v1/orgs/{orgID}/access-audit",
    { params: { path: { orgID: Number(id) }, query: { page, pageSize } } },
    options,
  );
}

export async function getOrgByID(id: string | number) {
  return apiClient.request("get", "/v1/orgs/{orgID}", {
    params: { path: { orgID: Number(id) } },
  });
}

export async function updateOrg(id: string | number, data: UpdateOrgRequest) {
  return apiClient.request("put", "/v1/orgs/{orgID}", {
    params: { path: { orgID: Number(id) } },
    body: data,
  });
}

export async function deleteOrg(id: string | number) {
  return apiClient.request("delete", "/v1/orgs/{orgID}", {
    params: { path: { orgID: Number(id) } },
  });
}

export function useUpdateOrgMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ orgID, data }: { orgID: string; data: UpdateOrgRequest }) =>
      updateOrg(orgID, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/orgs"] });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/orgs/{orgID}"] });
    },
  });
}

export function useDeleteOrgMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (orgID: string) => deleteOrg(orgID),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/orgs"] });
    },
  });
}
