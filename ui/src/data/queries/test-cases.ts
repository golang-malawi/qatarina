import $api, { apiClient } from "@/lib/api/query";
import {
  getTestCaseById,
  getInboxTestCases,
  getInboxTestCaseById,
  getInboxUnseenCount,
  getInboxNavigation,
  getInboxFilterOptions,
} from "@/services/TestCaseService";
import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { components } from "@/lib/api/v1";
import { getStoredUser } from "@/context/UserStorage";

type AssignedTestCaseListResponse =
  components["schemas"]["schema.AssignedTestCaseListResponse"];
type AssignedTestCase = components["schemas"]["schema.AssignedTestCase"];
type TestCaseResponse = components["schemas"]["schema.TestCaseResponse"];
type InboxNavigationResponse =
  components["schemas"]["schema.InboxNavigationResponse"];
type InboxFilterOptionsResponse =
  components["schemas"]["schema.InboxFilterOptionsResponse"];

const currentAccountId = () => getStoredUser()?.user_id ?? "anonymous";

export type TestCaseListQueryParams = {
  page?: number;
  pageSize?: number;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  search?: string;
  kind?: string;
  isDraft?: boolean;
  module?: string;
};

export const findTestCaseAllQueryOptions = (params?: TestCaseListQueryParams) =>
  $api.queryOptions("get", "/v1/test-cases", {
    params: { query: params },
  });

export const findTestCaseInboxQueryOptions = (
  includeClosed: boolean,
  page: number = 1,
  pageSize: number = 25,
  userId?: number,
) => {
  const accountId = userId ?? currentAccountId();
  return queryOptions({
    queryKey: ["testCases", "inbox", "user", accountId, includeClosed, page, pageSize],
    queryFn: async (): Promise<AssignedTestCaseListResponse> => {
      const res = await getInboxTestCases({ includeClosed, page, pageSize });
      return (res?.data ?? res) as AssignedTestCaseListResponse;
    },
  });
};

// Filters for the inbox list, applied by the server so they cover the whole inbox
export type InboxFilters = {
  includeClosed: boolean;
  unreadOnly: boolean;
  notRunOnly: boolean;
  search: string;
  projectId: string;
  environmentId: string;
  testPlanId: string;
  module: string;
};

export const emptyInboxFilters: InboxFilters = {
  includeClosed: false,
  unreadOnly: false,
  notRunOnly: false,
  search: "",
  projectId: "",
  environmentId: "",
  testPlanId: "",
  module: "",
};

export function hasActiveInboxFilters(filters: InboxFilters) {
  return Boolean(
    filters.search ||
      filters.projectId ||
      filters.environmentId ||
      filters.testPlanId ||
      filters.module ||
      filters.includeClosed ||
      filters.unreadOnly ||
      filters.notRunOnly,
  );
}

export const INBOX_PAGE_SIZE = 50;

// The inbox list loads page by page as you scroll. Used by both the list and grid views
// (same key, so they share the cache). Keeps the ["testCases", "inbox"] prefix so
// invalidating the inbox refreshes it.
export const inboxListInfiniteQueryOptions = (filters: InboxFilters) =>
  infiniteQueryOptions({
    queryKey: ["testCases", "inbox", "user", currentAccountId(), "list", filters],
    queryFn: async ({ pageParam }): Promise<AssignedTestCaseListResponse> => {
      const res = await getInboxTestCases({ ...filters, page: pageParam, pageSize: INBOX_PAGE_SIZE });
      return (res?.data ?? res) as AssignedTestCaseListResponse;
    },
    initialPageParam: 1,
    getNextPageParam: (lastPage, allPages) => {
      const total = lastPage?.pagination?.total ?? 0;
      const loaded = allPages.reduce((acc, page) => acc + (page?.test_cases?.length ?? 0), 0);
      return loaded < total ? allPages.length + 1 : undefined;
    },
  });

export const findInboxFilterOptionsQueryOptions = (includeClosed: boolean, projectId = "") =>
  queryOptions({
    queryKey: [
      "testCases",
      "inbox",
      "user",
      currentAccountId(),
      "filter-options",
      includeClosed,
      projectId,
    ],
    queryFn: async (): Promise<InboxFilterOptionsResponse> => {
      const res = await getInboxFilterOptions(includeClosed, projectId);
      return (res?.data ?? { projects: [], environments: [], test_plans: [], modules: [] }) as InboxFilterOptionsResponse;
    },
  });

// Shares the ["testCases", "inbox"] prefix so invalidating the inbox also refreshes the count
export const findInboxUnseenCountQueryOptions = () =>
  queryOptions({
    queryKey: ["testCases", "inbox", "user", currentAccountId(), "unseen-count"],
    queryFn: async (): Promise<number> => {
      const res = await getInboxUnseenCount();
      return res?.data?.unseen_count ?? 0;
    },
    refetchInterval: 60_000,
  });

// An inbox row is a test case in a test plan. Without a plan the server picks the
// open assignment of the test case.
export const findTestCaseInboxByIdQueryOptions = (id: string, testPlanID?: number) =>
  queryOptions({
    queryKey: [
      "testCases",
      "inbox",
      "user",
      currentAccountId(),
      id,
      testPlanID ?? 0,
    ],
    queryFn: async (): Promise<AssignedTestCase> => {
      // Fetch the test case directly so it is found no matter which inbox page it is on
      const res = await getInboxTestCaseById(id, testPlanID);
      const match = (res?.data ?? res) as AssignedTestCase | undefined;
      if (!match?.id) {
        throw new Error(`Inbox test case ${id} not found`);
      }
      return match;
    },
  });

// Previous/next rows and position in the inbox, in inbox order and limited by the same
// filters as the list. An inbox row is a test case in a test plan. Shares the
// ["testCases", "inbox"] prefix so it refreshes along with the inbox.
export const findInboxNavigationQueryOptions = (
  id: string,
  testPlanID: number,
  filters: InboxFilters = emptyInboxFilters,
) =>
  queryOptions({
    queryKey: [
      "testCases",
      "inbox",
      "user",
      currentAccountId(),
      id,
      testPlanID,
      "navigation",
      filters,
    ],
    queryFn: async (): Promise<InboxNavigationResponse> => {
      const res = await getInboxNavigation(id, testPlanID, filters);
      return (res?.data ?? res) as InboxNavigationResponse;
    },
  });

export const findTestCaseByIdQueryOptions = (id: string, viewerId?: number) =>
  queryOptions({
    queryKey: ["projectTestCases", id, viewerId],
    queryFn: async (): Promise<TestCaseResponse> => {
      const res = await getTestCaseById(id);
      if (!res.response.ok) {
        throw new Error(`Failed to fetch test case ${id} (${res.response.status})`);
      }
      return (res?.data ?? res) as TestCaseResponse;
    },
  });

export const testCasesByProjectIdQueryOptions = (
  projectID: string,
  params?: TestCaseListQueryParams,
) =>
  $api.queryOptions("get", "/v1/projects/{projectID}/test-cases", {
    params: { path: { projectID }, query: params },
    queryKey: [
      "projectTestCases",
      projectID,
      params?.page,
      params?.pageSize,
      params?.sortBy,
      params?.sortOrder,
      params?.search,
      params?.kind,
      params?.isDraft,
    ],
  });

export const findTestCaseSummaryQueryOptions = () =>
  queryOptions({
    queryKey: ["get", "/v1/me/test-cases/summary", "user", currentAccountId()],
    queryFn: async () => {
      const response = await apiClient.GET("/v1/me/test-cases/summary");
      if (response.error) throw response.error;
      if (!response.data) throw new Error("Inbox summary response was empty");
      return response.data;
    },
  });

export function findInboxTestCasesQueryOptions() {
  return queryOptions({
    queryKey: ["test-cases", "inbox", currentAccountId()],
    queryFn: () => getInboxTestCases(),
  });
}