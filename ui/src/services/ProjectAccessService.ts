import $api from "@/lib/api/query";
import type { components } from "@/lib/api/v1";

export type ProjectAccess = components["schemas"]["schema.ProjectAccessResponse"];
export type ProjectMember = components["schemas"]["schema.ProjectMember"];
export type ProjectRole = "admin" | "editor" | "viewer";
export type ProjectAccessAuditEntry =
  components["schemas"]["schema.ProjectAccessAuditEntry"];
export type OwnedProject = components["schemas"]["schema.OwnedProject"];

export const PROJECT_ROLES: ProjectRole[] = ["admin", "editor", "viewer"];

/** What the signed-in user may do on a project. */
export function useProjectAccessQuery(projectID: number) {
  return $api.useQuery(
    "get",
    "/v1/projects/{projectID}/access",
    { params: { path: { projectID } } },
    { enabled: Number.isFinite(projectID) && projectID > 0 },
  );
}

export function useProjectMembersQuery(projectID: number) {
  return $api.useQuery("get", "/v1/projects/{projectID}/members", {
    params: { path: { projectID } },
  });
}

export function useAddProjectMemberMutation() {
  return $api.useMutation("post", "/v1/projects/{projectID}/members");
}

export function useUpdateProjectMemberRoleMutation() {
  return $api.useMutation("put", "/v1/projects/{projectID}/members/{userID}");
}

export function useRemoveProjectMemberMutation() {
  return $api.useMutation("delete", "/v1/projects/{projectID}/members/{userID}");
}

export function useTransferProjectOwnershipMutation() {
  return $api.useMutation("post", "/v1/projects/{projectID}/transfer-ownership");
}

export function useUpdateProjectVisibilityMutation() {
  return $api.useMutation("post", "/v1/projects/{projectID}/visibility");
}

export function useProjectAccessAuditQuery(
  projectID: number,
  page: number,
  pageSize: number,
  options?: { enabled?: boolean },
) {
  return $api.useQuery(
    "get",
    "/v1/projects/{projectID}/access-audit",
    { params: { path: { projectID }, query: { page, pageSize } } },
    options,
  );
}

export function useUserOwnedProjectsQuery(userID: number, options?: { enabled?: boolean }) {
  return $api.useQuery(
    "get",
    "/v1/users/{userID}/owned-projects",
    { params: { path: { userID } } },
    options,
  );
}

/** The message in an API error (a problem detail), for toasts. */
export function apiErrorMessage(err: unknown, fallback: string): string {
  if (err && typeof err === "object") {
    const e = err as { detail?: string; title?: string; message?: string };
    return e.detail || e.message || e.title || fallback;
  }
  return fallback;
}
