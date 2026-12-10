import { apiClient } from "@/lib/api/query";
import $api from "@/lib/api/query";
import type { components } from "@/lib/api/v1";

export function useTestCasesQuery() {
  return $api.useQuery("get", "/v1/test-cases");
}

export function useProjectTestersQuery(projectID: string) {
  return $api.useQuery("get", "/v1/projects/{projectID}/testers", {
    params: { path: { projectID: Number(projectID) } },  
  });
}

export function useTestCaseQuery(testCaseID: string) {
  return $api.useQuery("get", "/v1/test-cases/{testCaseID}", {
    params: { path: { testCaseID } },
  });
}

export function useCreateTestCaseMutation() {
  return $api.useMutation("post", "/v1/test-cases");
}

export function useProjectTestCasesQuery(projectID: string) {
  return $api.useQuery("get", "/v1/projects/{projectID}/test-cases", {
    params: { path: { projectID } },
  });
}

export function useTestCaseRelationsQuery(testCaseID: string) {
  return $api.useQuery("get", "/v1/test-cases/{testCaseID}/relations", {
    params: { path: { testCaseID } },
  });
}

export function useCreateTestCaseRelationMutation() {
  return $api.useMutation("post", "/v1/test-cases/{testCaseID}/relations");
}

export function useDeleteTestCaseRelationMutation() {
  return $api.useMutation(
    "delete",
    "/v1/test-cases/{testCaseID}/relations/{relationID}",
  );
}

export async function getTestCases() {
  return apiClient.request("get", "/v1/test-cases");
}

type InboxFilterParams = {
  includeClosed?: boolean;
  search?: string;
  projectId?: string;
  environmentId?: string;
  testPlanId?: string;
  module?: string;
  viewState?: string;
  runState?: string;
};

// Query parameters shared by the inbox list and Previous/Next navigation
function inboxFilterQuery(params?: InboxFilterParams) {
  return {
    includeClosed: params?.includeClosed ?? false,
    search: params?.search || undefined,
    projects: params?.projectId || undefined,
    environmentID: params?.environmentId ? Number(params.environmentId) : undefined,
    testPlanFilter: params?.testPlanId ? Number(params.testPlanId) : undefined,
    module: params?.module || undefined,
    viewState: params?.viewState || undefined,
    runState: params?.runState || undefined,
  };
}

export async function getInboxTestCases(
  params?: InboxFilterParams & { page?: number; pageSize?: number },
) {
  return apiClient.request("get", "/v1/me/test-cases/inbox", {
    params: {
      query: {
        ...inboxFilterQuery(params),
        page: params?.page ?? 1,
        pageSize: params?.pageSize ?? 10,
      },
    },
  });
}

// With a project, environments, test plans and modules only come from that project
export async function getInboxFilterOptions(includeClosed: boolean, projectId?: string) {
  return apiClient.request("get", "/v1/me/test-cases/inbox/filter-options", {
    params: { query: { includeClosed, projects: projectId || undefined } },
  });
}

/**
 * Fetches a test case from the inbox in a test plan. Without a test plan the
 * server picks the open assignment of the test case.
 */
export async function getInboxTestCaseById(testCaseID: string, testPlanID?: number) {
  return apiClient.request("get", "/v1/me/test-cases/inbox/{testCaseID}", {
    params: { path: { testCaseID }, query: testPlanID ? { testPlanID } : {} },
  });
}

// An inbox row is a test case in a test plan, so navigation needs both
export async function getInboxNavigation(
  testCaseID: string,
  testPlanID: number,
  filters?: InboxFilterParams,
) {
  return apiClient.request("get", "/v1/me/test-cases/inbox/{testCaseID}/navigation", {
    params: { path: { testCaseID }, query: { ...inboxFilterQuery(filters), testPlanID } },
  });
}

export async function getInboxUnseenCount() {
  return apiClient.request("get", "/v1/me/test-cases/inbox/unseen-count");
}

export async function markInboxTestCaseViewed(testCaseID: string, testPlanID: number) {
  return apiClient.request("post", "/v1/me/test-cases/inbox/{testCaseID}/view", {
    params: { path: { testCaseID }, query: { testPlanID } },
  });
}

export async function getTestCasesByTestPlanID(testPlanID: number) {
  return apiClient.request("get", "/v1/test-plans/{testPlanID}/test-cases", {
    params: { path: { testPlanID: testPlanID } },
  });
}

export async function getTestCaseById(testCaseID: string) {
  return apiClient.request("get", "/v1/test-cases/{testCaseID}", {
    params: { path: { testCaseID } },
  });
}

export async function createTestCase(
  data: components["schemas"]["schema.CreateTestCaseRequest"],
) {
  return apiClient.request("post", "/v1/test-cases", { body: data as any });
}

export async function validateTestCaseScript(file: File, runner: string) {
  const formData = new FormData();
  formData.append("script_file", file);
  formData.append("runner", runner);

  const res = await apiClient.request(
    "post",
    "/v1/test-cases/validate-script" as any,
    {
      body: formData as any,
    },
  );

  if (res.error) {
    throw new Error(res.error.detail || "Script validation failed");
  }

  return res.data as { valid: boolean; output: string; state: string };
}

export async function importTestCasesFromFile(
  projectId: string,
  file: File,
): Promise<{ message: string }> {
  const formData = new FormData();
  formData.append("projectID", projectId);
  formData.append("file", file);

  const res = await apiClient.request("post", "/v1/test-cases/import-file", {
    body: formData as any,
  });

  if (res.error) {
    throw new Error(res.error.detail || "Failed to import test cases");
  }

  return res.data as { message: string };
}

export async function markTestCaseAsDraft(testCaseID: string) {
  return apiClient.request("post", "/v1/test-cases/{testCaseID}/mark-draft", {
    params: { path: { testCaseID } },
  });
}
export async function unMarkTestCaseAsDraft(testCaseID: string) {
  return apiClient.request("post", "/v1/test-cases/{testCaseID}/unmark-draft", {
    params: { path: { testCaseID } },
  });
}

export function useClosedTestCasesQuery(projectID: string) {
  return $api.useQuery("get", "/v1/projects/{projectID}/test-cases/closed", {
    params: { path: { projectID } },
  });
}

export function useFailingTestCasesQuery(projectID: string) {
  return $api.useQuery("get", "/v1/projects/{projectID}/test-cases/failing", {
    params: { path: { projectID } },
  });
}

export function useScheduledTestCasesQuery(projectID: string) {
  return $api.useQuery("get", "/v1/projects/{projectID}/test-cases/scheduled", {
    params: { path: { projectID } },
  });
}

export function useBlockedTestCasesQuery(projectID: string) {
  return $api.useQuery("get", "/v1/projects/{projectID}/test-cases/blocked", {
    params: { path: { projectID } },
  });
}

export function useUpdateTestCaseMutation() {
  return $api.useMutation("post", "/v1/test-cases/{testCaseID}");
}

export async function deleteTestCase(testCaseID: string) {
  return apiClient.request("delete", "/v1/test-cases/{testCaseID}", {
    params: { path: { testCaseID } },
  });
}

export function useDeleteTestCaseMutation() {
  return $api.useMutation("delete", "/v1/test-cases/{testCaseID}");
}

export function useSuggestedTestCasesQuery(projectID: string) {
  return $api.useQuery("get", "/v1/projects/{projectID}/test-cases/suggested", {
    params: { path: { projectID } },
  });
}

export async function approveSuggestedTestCase(testCaseID: string) {
  return apiClient.request("post", "/v1/test-cases/{testCaseID}/accept", {
    params: { path: { testCaseID } },
  });
}

export async function rejectSuggestedTestCase(testCaseID: string) {
  return apiClient.request("delete", "/v1/test-cases/{testCaseID}/reject", {
    params: { path: { testCaseID } },
  });
}

export function useScriptTestCasesQuery(testPlanID: number) {
  return $api.useQuery("get", "/v1/test-plans/{testPlanID}/script-test-cases", {
    params: { path: { testPlanID } },
  });
}

export async function getScriptTestCasesByTestPlanID(testPlanID: number) {
  return apiClient.request(
    "get",
    "/v1/test-plans/{testPlanID}/script-test-cases",
    {
      params: { path: { testPlanID } },
    },
  );
}

export async function branchTestCase(testCaseID: string) {
  return apiClient.request("post", "/v1/test-cases/{testCaseID}/branch", {
    params: { path: { testCaseID } },
  });
}

export function useTransferTestCaseMutation() {
  return $api.useMutation("post", "/v1/test-cases/{testCaseID}/transfer");
}

export async function transferTestCase(
  testCaseID: string,
  data: components["schemas"]["schema.TransferTestCaseRequest"], // adjust schema name if needed based on generated types
) {
  return apiClient.request("post", "/v1/test-cases/{testCaseID}/transfer", {
    params: { path: { testCaseID } },
    body: data as any,
  });
}

export interface ExportedTestCasePayload {
  title: string;
  description: string;
  kind: string;
  code: string;
  featureOrModule: string;
  tags: string[];
  isDraft: boolean;
}

export type ExportFileFormat = "CSV" | "XLSX" | "JSON";

const exportFileExtensions: Record<ExportFileFormat, string> = {
  CSV: ".csv",
  XLSX: ".xlsx",
  JSON: ".json",
};

export type TestCaseSelection = components["schemas"]["schema.TestCaseSelection"];

/** Either the test cases to export, or a selection the server loads them from */
export type ExportTestCasesPayload = {
  filename: string;
  fileformat: ExportFileFormat;
} & (
  | { testcases: ExportedTestCasePayload[]; selection?: never }
  | { selection: TestCaseSelection; testcases?: never }
);

function problemDetail(error: unknown, fallback: string) {
  return typeof error === "object" && (error as any)?.detail
    ? String((error as any).detail)
    : fallback;
}

/** Deletes the selected test cases of a project, all or none */
export async function bulkDeleteTestCases(selection: TestCaseSelection) {
  const res = await apiClient.request("post", "/v1/test-cases/bulk-delete", {
    body: { selection },
  });
  if (res.error) {
    throw new Error(problemDetail(res.error, "Failed to delete test cases"));
  }
  return res.data;
}

export type SelectionDrafts = components["schemas"]["schema.SelectionDraftsResponse"];

/**
 * Lists the drafts in a selection, including "select all" across pages that are not
 * loaded. Drafts cannot be assigned to testers, so they are skipped when the
 * selection is used in a test plan.
 */
export async function findSelectionDrafts(selection: TestCaseSelection): Promise<SelectionDrafts> {
  const res = await apiClient.request("post", "/v1/test-cases/selection-drafts", {
    body: { selection },
  });
  if (res.error || !res.data) {
    throw new Error(problemDetail(res.error, "Failed to check the selection for drafts"));
  }
  return res.data;
}

/** Moves the selected test cases of a project to another project, all or none */
export async function bulkTransferTestCases(
  body: components["schemas"]["schema.BulkTransferTestCasesRequest"],
) {
  const res = await apiClient.request("post", "/v1/test-cases/bulk-transfer", {
    body,
  });
  if (res.error) {
    throw new Error(problemDetail(res.error, "Failed to transfer test cases"));
  }
  return res.data;
}

/**
 * Export test cases to a CSV/XLSX/JSON file and trigger a browser download.
 * The endpoint responds with a binary file (octet-stream) and a
 * Content-Disposition header containing the file name.
 */
export async function exportTestCasesToFile(payload: ExportTestCasesPayload) {
  const res = await apiClient.request(
    "post",
    "/v1/test-cases/export-file" as any,
    {
      body: payload as any,
      parseAs: "blob",
    },
  );

  if (res.error) {
    const detail =
      typeof res.error === "object" && (res.error as any)?.detail
        ? (res.error as any).detail
        : "Failed to export test cases";
    throw new Error(detail);
  }

  // Build the file name from what the user typed. We intentionally do
  // NOT rely on the Content-Disposition header because browsers refuse to
  // expose it cross-origin unless the server sets
  // Access-Control-Expose-Headers: Content-Disposition.
  const extension = exportFileExtensions[payload.fileformat];
  const baseName = payload.filename.trim() || "qatarina-testcases";
  const fileName = baseName.endsWith(extension)
    ? baseName
    : `${baseName}${extension}`;

  const blob = res.data as unknown as Blob;
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = fileName;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}