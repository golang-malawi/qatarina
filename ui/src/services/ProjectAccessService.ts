import $api from "@/lib/api/query";
import type { components } from "@/lib/api/v1";

type Schemas = components["schemas"];
export type ProjectAccess = Schemas["schema.ProjectAccessResponse"];
export type ProjectCollaborator = Schemas["schema.ProjectCollaborator"];
export type AccessAuditEntry = Schemas["schema.AccessAuditEntry"];
export type PermissionInfo = Schemas["schema.PermissionInfo"];
export type AccountDeletionCheck = Schemas["schema.AccountDeletionCheck"];

/**
 * The permissions the API checks, as keys. Roles are sets of these; see
 * internal/services/permissions.go.
 */
export type Permission =
  | "org.update"
  | "org.delete"
  | "org.manage_members"
  | "org.manage_roles"
  | "project.create"
  | "project.view"
  | "project.update"
  | "project.delete"
  | "project.manage_access"
  | "project.transfer"
  | "test_case.create"
  | "test_case.update"
  | "test_case.delete"
  | "test_plan.create"
  | "test_plan.update"
  | "test_plan.delete"
  | "test_run.execute"
  | "test_run.delete"
  | "comment.create"
  | "comment.moderate"
  | "module.manage"
  | "module.delete"
  | "environment.manage"
  | "environment.delete"
  | "report.create"
  | "report.delete"
  | "document.create"
  | "document.delete"
  | "tester.manage"
  | "tester.remove";

/** What the signed-in user may do on a project. */
export function useProjectAccessQuery(projectID: number) {
  return $api.useQuery(
    "get",
    "/v1/projects/{projectID}/access",
    { params: { path: { projectID } } },
    { enabled: Number.isFinite(projectID) && projectID > 0 },
  );
}

export function usePermissionsQuery() {
  return $api.useQuery("get", "/v1/permissions", {}, { staleTime: Infinity });
}

export function useProjectCollaboratorsQuery(projectID: number) {
  return $api.useQuery("get", "/v1/projects/{projectID}/collaborators", {
    params: { path: { projectID } },
  });
}

export function useAddProjectCollaboratorMutation() {
  return $api.useMutation("post", "/v1/projects/{projectID}/collaborators");
}

export function useUpdateProjectCollaboratorRoleMutation() {
  return $api.useMutation("put", "/v1/projects/{projectID}/collaborators/{userID}");
}

export function useRemoveProjectCollaboratorMutation() {
  return $api.useMutation("delete", "/v1/projects/{projectID}/collaborators/{userID}");
}

export function useUpdateProjectVisibilityMutation() {
  return $api.useMutation("post", "/v1/projects/{projectID}/visibility");
}

export function useTransferProjectMutation() {
  return $api.useMutation("post", "/v1/projects/{projectID}/transfer");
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

export function useAccountDeletionCheckQuery(userID: number, options?: { enabled?: boolean }) {
  return $api.useQuery(
    "get",
    "/v1/users/{userID}/deletion-check",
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

/** The roles of a project's organization, which collaborators can be given. */
export function useProjectRolesQuery(projectID: number) {
  return $api.useQuery("get", "/v1/projects/{projectID}/roles", {
    params: { path: { projectID } },
  });
}
