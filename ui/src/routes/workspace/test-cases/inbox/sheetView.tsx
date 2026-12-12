import React, { useState, useRef, useCallback, useMemo, useEffect } from "react";
import {
  Box,
  Flex,
  Heading,
  Button,
  Table,
  Textarea,
  Text,
  Badge,
  Spinner,
  Wrap,
  WrapItem,
  Separator,
  Input,
} from "@chakra-ui/react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { components } from "@/lib/api/v1";
import {
  queryOptions,
  useMutation,
  useInfiniteQuery,
  useQueries,
  useQueryClient,
} from "@tanstack/react-query";
import {
  findTestCaseSummaryQueryOptions,
  inboxListInfiniteQueryOptions,
  type InboxFilters,
} from "@/data/queries/test-cases";
import {
  createTestRun,
  executeTestRun,
  getTestRunsByPlan,
  uploadTestRunAttachment,
} from "@/services/TestRunService";
import { IconPaperclip, IconX } from "@tabler/icons-react";
import { toaster } from "@/components/ui/toaster";
import { useAuth } from "@/hooks/isLoggedIn";
import { apiClient } from "@/lib/api/query";
import { MarkdownChecklist } from "@/components/MarkdownChecklist";
import {
  applyChecklistState,
  readChecklistState,
  resetChecklistState,
  useChecklistState,
} from "@/lib/markdown-checklist";
import { descriptionChecklistKey } from "@/lib/preconditions-checklist";
import { useTranslation } from "react-i18next";
import { invalidateTestPlanProgress } from "@/services/TestPlanService";

// Runs for a test plan; shared by every row from the same plan
const testRunsByPlanQueryOptions = (testPlanId: number) =>
  queryOptions({
    queryKey: ["testRuns", testPlanId],
    queryFn: async () => {
      const res = await (apiClient.GET as any)("/v1/test-plans/{testPlanID}/test-runs", {
        params: { path: { testPlanID: testPlanId.toString() } },
      });
      if (res.error) throw new Error("Failed to fetch test runs");
      return res.data;
    },
  });

const lastResultKey = (testPlanId?: number, testCaseId?: string) =>
  `${testPlanId ?? ""}:${testCaseId ?? ""}`;

// Filter values for the per-column filter row; empty string means "any"
type ColumnFilters = {
  code: string;
  title: string;
  project: string;
  environment: string;
  lastResult: string;
};

const emptyColumnFilters: ColumnFilters = {
  code: "",
  title: "",
  project: "",
  environment: "",
  lastResult: "",
};

type AssignedTestCase = components["schemas"]["schema.AssignedTestCase"];

type SheetExecutionDraft = {
  status: "passed" | "failed";
  resultText: string;
  expectedResult?: string;
  environmentId?: number;
  testedOn: string;
  attachments: File[];
};

type PendingSheetExecution = {
  runId: string;
  draft: SheetExecutionDraft;
};

type SheetMutationVariables = {
  tc: AssignedTestCase;
  draft: SheetExecutionDraft;
  runId?: string;
};

type SheetMutationOutcome = {
  runId: string;
  failedUploads: string[];
  error?: Error;
};

// Same file types the inbox test case view accepts
const ATTACHMENT_ACCEPT = ".txt,.md,.pdf,.docx,.jpg,.jpeg,.png,.svg";
const EMPTY_UUID = "00000000-0000-0000-0000-000000000000";

const isSavedDraft = (
  run: components["schemas"]["schema.TestRunResponse"],
  draft: SheetExecutionDraft,
) => {
  const resultId = run.latest_result_id;
  if (!resultId || resultId.toLowerCase() === EMPTY_UUID) return false;

  return (
    run.result_state === draft.status &&
    run.actual_result === draft.resultText &&
    (!draft.expectedResult || run.expected_result === draft.expectedResult) &&
    run.environment_id === (draft.environmentId ?? 0)
  );
};

// Drafts can't be tested yet, and closed test cases and test cases of closed test
// plans no longer accept results, same as the inbox test case view
const isLocked = (tc: AssignedTestCase) =>
  Boolean(tc.is_draft || tc.is_closed || tc.is_test_plan_closed);

// A row is a test case in a test plan, the same test case can show once per plan,
// so typed statuses, results and attachments are kept per row
const rowKey = (tc: AssignedTestCase) => `${tc.test_plan_id ?? 0}:${tc.id ?? ""}`;

// Tickable markdown checklist whose ticks are shared with the inbox test case view
function SharedChecklist({
  storageKey,
  markdown,
  readOnly,
  itemLabel,
}: {
  storageKey: string;
  markdown: string;
  readOnly?: boolean;
  itemLabel?: string;
}) {
  const checklist = useChecklistState(storageKey, markdown);
  return (
    <MarkdownChecklist
      markdown={markdown}
      checked={checklist.checked}
      onToggle={readOnly ? undefined : checklist.toggle}
      onReset={checklist.reset}
      itemLabel={itemLabel}
    />
  );
}

// Sentinel option values for rows with no environment / no run yet
const NOT_SPECIFIED = "__none__";
const NO_RUN = "__no_run__";

// Native selects can't take Chakra style props, so they use the theme's CSS
// variables directly and follow light/dark mode like the rest of the sheet
const selectStyle: React.CSSProperties = {
  width: "100%",
  padding: "4px 6px",
  borderRadius: "4px",
  border: "1px solid var(--chakra-colors-border-emphasized)",
  background: "var(--chakra-colors-bg-surface)",
  color: "var(--chakra-colors-fg)",
  fontSize: "12px",
  fontWeight: "normal",
};

const filterSelectStyle: React.CSSProperties = { ...selectStyle, padding: "2px 4px" };

interface SheetViewProps {
  projectMap: Record<number, string>;
  environmentMap: Record<number, string>;
  // Search, project, environment, module and open/closed come from the inbox toolbar
  // and are applied by the server; the column filters below narrow the loaded rows further
  filters: InboxFilters;
}

export function SheetView({
  projectMap,
  environmentMap,
  filters,
}: SheetViewProps) {
  const { t } = useTranslation();
  const [columnFilters, setColumnFilters] = useState<ColumnFilters>(emptyColumnFilters);
  const setColumnFilter = (key: keyof ColumnFilters, value: string) =>
    setColumnFilters((prev) => ({ ...prev, [key]: value }));
  const [sheetStatuses, setSheetStatuses] = useState<Record<string, "passed" | "failed">>({});
  const [sheetResults, setSheetResults] = useState<Record<string, string>>({});
  const [sheetAttachments, setSheetAttachments] = useState<Record<string, File[]>>({});
  const [pendingExecutions, setPendingExecutions] = useState<Record<string, PendingSheetExecution>>({});
  const setRowResult = (key: string, result: string) =>
    setSheetResults((prev) => ({ ...prev, [key]: result }));
  const setRowAttachments = (testCaseId: string, files: File[]) =>
    setSheetAttachments((prev) => ({ ...prev, [testCaseId]: files }));
  const [selectedTestCaseForDetails, setSelectedTestCaseForDetails] =
    useState<components["schemas"]["schema.AssignedTestCase"] | null>(null);

  const queryClient = useQueryClient();
  const auth = useAuth();
  const currentUser = auth.user;

  const {
    data,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
    isPending,
    error,
  } = useInfiniteQuery(inboxListInfiniteQueryOptions(filters));

  const testCases = useMemo(
    () => data?.pages.flatMap((page: any) => page?.test_cases ?? []) ?? [],
    [data]
  );

  // Last result per test case, looked up here (not per row) so it can be filtered on
  const testPlanIds = useMemo(
    () =>
      Array.from(
        new Set(
          testCases
            .map((tc) => tc.test_plan_id)
            .filter((id): id is number => Boolean(id)),
        ),
      ),
    [testCases],
  );
  const testRunsQueries = useQueries({
    queries: testPlanIds.map((id) => testRunsByPlanQueryOptions(id)),
  });
  const lastResultByTestCase = useMemo(() => {
    const map: Record<string, string> = {};
    testRunsQueries.forEach((query, idx) => {
      const runs = (query.data as any)?.test_runs ?? [];
      runs.forEach((r: any) => {
        const key = lastResultKey(testPlanIds[idx], r.test_case_id);
        // Keep the first run listed for a test case, as the row did before
        if (!(key in map)) map[key] = r.result_state ?? "";
      });
    });
    return map;
  }, [testRunsQueries, testPlanIds]);

  // Options for the column filters, built from the test cases loaded so far
  const projectFilterOptions = useMemo(
    () =>
      Array.from(new Set(testCases.map((tc) => tc.project_id).filter(Boolean))).map((id) => ({
        value: String(id),
        label: projectMap[id as number] ?? `Project ${id}`,
      })),
    [testCases, projectMap],
  );

  const environmentFilterOptions = useMemo(() => {
    const ids = Array.from(new Set(testCases.map((tc) => tc.environment_id).filter(Boolean)));
    const options = ids.map((id) => ({
      value: String(id),
      label: environmentMap[id as number] ?? `Environment ${id}`,
    }));
    if (testCases.some((tc) => !tc.environment_id)) {
      options.push({
        value: NOT_SPECIFIED,
        label: t("test_cases.sheet_view.not_specified", "Not specified"),
      });
    }
    return options;
  }, [testCases, environmentMap, t]);

  const lastResultOf = useCallback(
    (tc: components["schemas"]["schema.AssignedTestCase"]) =>
      lastResultByTestCase[lastResultKey(tc.test_plan_id, tc.id)] || "",
    [lastResultByTestCase],
  );

  const lastResultFilterOptions = useMemo(() => {
    const states = Array.from(
      new Set(testCases.map((tc) => lastResultOf(tc).toLowerCase()).filter(Boolean)),
    );
    const options = states.map((state) => ({ value: state, label: state.toUpperCase() }));
    if (testCases.some((tc) => !lastResultOf(tc))) {
      options.push({ value: NO_RUN, label: t("test_cases.sheet_view.no_run", "NO RUN") });
    }
    return options;
  }, [testCases, lastResultOf, t]);

  // Apply the column filters client-side
  const filteredTestCases = useMemo(() => {
    const code = columnFilters.code.trim().toLowerCase();
    const title = columnFilters.title.trim().toLowerCase();

    return testCases.filter((tc) => {
      if (code && !(tc.code || `#${tc.id}`).toLowerCase().includes(code)) return false;
      if (title && !(tc.title ?? "").toLowerCase().includes(title)) return false;
      if (columnFilters.project && String(tc.project_id) !== columnFilters.project) return false;
      if (columnFilters.environment) {
        const env = tc.environment_id ? String(tc.environment_id) : NOT_SPECIFIED;
        if (env !== columnFilters.environment) return false;
      }
      if (columnFilters.lastResult) {
        const result = lastResultOf(tc).toLowerCase() || NO_RUN;
        if (result !== columnFilters.lastResult) return false;
      }
      return true;
    });
  }, [testCases, columnFilters, lastResultOf]);

  const isFiltering = Object.values(columnFilters).some((v) => v.trim() !== "");
  const totalTestCases = data?.pages[0]?.pagination?.total ?? testCases.length;

  const clearFilters = () => {
    setColumnFilters(emptyColumnFilters);
  };

  // Rows load page by page as you scroll. While filtering, load the rest so the
  // filter covers the whole inbox and not just the rows scrolled in so far.
  useEffect(() => {
    if (isFiltering && hasNextPage && !isFetchingNextPage) {
      fetchNextPage();
    }
  }, [isFiltering, hasNextPage, isFetchingNextPage, fetchNextPage]);

  // Infinite scroll observer
  const observerRef = useRef<IntersectionObserver | null>(null);
  const lastElementRef = useCallback(
    (node: HTMLTableRowElement | null) => {
      if (isFetchingNextPage) return;
      if (observerRef.current) observerRef.current.disconnect();

      observerRef.current = new IntersectionObserver((entries) => {
        if (entries[0].isIntersecting && hasNextPage) {
          fetchNextPage();
        }
      });

      if (node) observerRef.current.observe(node);
    },
    [isFetchingNextPage, hasNextPage, fetchNextPage]
  );

  // Mutation for recording results
  const executeSheetMutation = useMutation({
    mutationFn: async ({
      tc,
      draft,
      runId: existingRunId,
    }: SheetMutationVariables): Promise<SheetMutationOutcome> => {
      if (!tc.id) throw new Error("Test case ID is missing.");
      if (!draft.resultText.trim()) throw new Error("Observed behaviour (result) is required.");
      if (isLocked(tc) && !existingRunId) {
        throw new Error("Draft and closed test cases, and test cases of closed test plans, can't be recorded.");
      }
      if (!currentUser?.user_id) throw new Error("User ID is missing.");
      if (!tc.project_id || !tc.test_plan_id) {
        throw new Error("Project ID or Test Plan ID is missing.");
      }

      let runId = existingRunId;
      if (!runId) {
        const run = await createTestRun({
          test_case_id: tc.id,
          test_plan_id: tc.test_plan_id,
          project_id: tc.project_id,
          owner_id: currentUser.user_id,
          tested_by_id: currentUser.user_id,
          assigned_to_id: currentUser.user_id,
        });
        runId = run.id;
      }
      if (!runId) throw new Error("Run ID is missing.");

      let resultId: string | undefined;
      if (existingRunId) {
        try {
          const planRuns = await getTestRunsByPlan(String(tc.test_plan_id));
          const existingRun = planRuns?.test_runs?.find((run) => run.id === existingRunId);
          if (!existingRun) {
            return {
              runId,
              failedUploads: [],
              error: new Error("Could not find the existing test run to resume."),
            };
          }
          if (isSavedDraft(existingRun, draft)) {
            resultId = existingRun.latest_result_id;
          }
        } catch (error) {
          return {
            runId,
            failedUploads: [],
            error: error instanceof Error ? error : new Error(String(error)),
          };
        }
      }

      if (!resultId) {
        try {
          const response = await executeTestRun(runId, {
            test_run_id: runId,
            result_state: draft.status,
            actual_result: draft.resultText,
            expected_result: draft.expectedResult,
            environment_id: draft.environmentId,
            tested_on: draft.testedOn,
            is_closed: false,
          });
          if (response.error || !response.response?.ok) {
            return {
              runId,
              failedUploads: [],
              error: new Error(
                `Failed to save test result${response.response?.status ? ` (${response.response.status})` : ""}`,
              ),
            };
          }
          resultId = response.data?.result_id;
        } catch (error) {
          return {
            runId,
            failedUploads: [],
            error: error instanceof Error ? error : new Error(String(error)),
          };
        }
      }

      // Upload attachments once the result exists. The result is already saved at this
      // point, so report failed uploads separately instead of failing the whole record.
      const failedUploads: string[] = [];
      for (const file of draft.attachments) {
        try {
          if (!resultId) throw new Error("Missing result_id");
          await uploadTestRunAttachment(resultId, file);
        } catch {
          failedUploads.push(file.name);
        }
      }

      return { runId, failedUploads };
    },
    onSuccess: (outcome, variables) => {
      if (outcome.error) {
        const key = rowKey(variables.tc);
        setPendingExecutions((prev) => ({
          ...prev,
          [key]: { runId: outcome.runId, draft: variables.draft },
        }));
        toaster.create({
          title: t("test_cases.toast.error", "Error"),
          description: t(
            "test_cases.sheet_view.toast.recovery_error",
            "Could not confirm the result for run {{runId}}. Use Resume existing run to check it before retrying.",
            { runId: outcome.runId },
          ),
          type: "error",
        });
        return;
      }

      const { failedUploads } = outcome;
      toaster.create({
        title: t("test_cases.toast.success", "Success"),
        description: t("test_cases.sheet_view.toast.success_desc", "Test result recorded via Sheet View"),
        type: "success",
      });
      if (failedUploads.length > 0) {
        toaster.create({
          title: t("test_cases.sheet_view.toast.attachments_failed", "Some attachments were not uploaded"),
          description: failedUploads.join(", "),
          type: "warning",
        });
      }
      if (variables.tc.id) {
        const key = rowKey(variables.tc);
        setPendingExecutions((prev) => {
          const next = { ...prev };
          delete next[key];
          return next;
        });
        setSheetResults((prev) =>
          (prev[key] ?? "") === variables.draft.resultText
            ? { ...prev, [key]: "" }
            : prev,
        );
        setRowAttachments(rowKey(variables.tc), []);
      }
      queryClient.invalidateQueries({ queryKey: ["testCases", "inbox"] });
      queryClient.invalidateQueries(findTestCaseSummaryQueryOptions);
      // Clear the ticked steps for the next run, as the inbox view does
      if (variables.tc.id) {
        resetChecklistState(descriptionChecklistKey(currentUser?.user_id, variables.tc.id));
      }
      if (variables.tc.test_plan_id) {
        invalidateTestPlanProgress(queryClient, variables.tc.test_plan_id);
      }
    },
    onError: () => {
      toaster.create({
        title: t("test_cases.toast.error", "Error"),
        description: t("test_cases.sheet_view.toast.error_desc", "Failed to record test result"),
        type: "error",
      });
    },
  });

  const recordSheetResult = (
    tc: AssignedTestCase,
    status: "passed" | "failed",
    resultText: string,
  ) => {
    const key = rowKey(tc);
    const pendingExecution = pendingExecutions[key];
    const draft = pendingExecution?.draft ?? {
      status,
      resultText,
      expectedResult: tc.description && tc.id && currentUser?.user_id
        ? applyChecklistState(
            tc.description,
            readChecklistState(descriptionChecklistKey(currentUser?.user_id, tc.id), tc.description),
          )
        : tc.description,
      environmentId: tc.environment_id,
      testedOn: new Date().toISOString(),
      attachments: sheetAttachments[key] ?? [],
    };
    executeSheetMutation.mutate({
      tc,
      draft,
      runId: pendingExecution?.runId,
    });
  };

  if (isPending) {
    return (
      <Flex justify="center" align="center" h="full" w="full">
        <Spinner size="xl" color="brand.solid" />
      </Flex>
    );
  }

  if (error) {
    return (
      <Box p={6} textAlign="center" color="fg.error">
        {t("test_cases.sheet_view.error_loading", "Error loading sheet view test cases.")}
      </Box>
    );
  }

  return (
    <Box display="flex" flexDirection="column" h="full" w="full" p={0} m={0}>
      {/* Search, filters and the view switch live in the inbox toolbar above.
          This bar only appears while the grid's own column filters are in use. */}
      {isFiltering && (
        <Flex align="center" gap={2} px={3} py={2} flexShrink={0}>
          <Text fontSize="xs" color="fg.muted">
            {t("test_cases.sheet_view.filter.showing", "Showing {{shown}} of {{total}}", {
              shown: filteredTestCases.length,
              total: totalTestCases,
            })}
            {hasNextPage &&
              ` ${t("test_cases.sheet_view.filter.loading_rest", "(loading the rest...)")}`}
          </Text>
          <Button size="xs" variant="ghost" colorPalette="brand" onClick={clearFilters}>
            {t("test_cases.sheet_view.filter.clear", "Clear column filters")}
          </Button>
        </Flex>
      )}

      <Box flex="1" overflowY="auto" borderTop="1px solid" borderBottom="1px solid" borderColor="border" bg="bg.surface" w="full">
        <Table.Root
          size="sm"
          variant="outline"
          css={{
            borderCollapse: "collapse",
            tableLayout: "fixed",
            width: "100%",
            // Long words break onto a new line instead of spilling into the next cell
            "& td": { overflowWrap: "anywhere", wordBreak: "break-word" },
          }}
        >
          <Table.Header
            position="sticky"
            top={0}
            zIndex={1}
            bg="bg.subtle"
            css={{
              "& th": { borderColor: "border" },
              // Column titles only; the filter row below keeps normal text
              "& tr:first-of-type th": {
                color: "fg.muted",
                fontSize: "11px",
                fontWeight: "semibold",
                textTransform: "uppercase",
                letterSpacing: "0.04em",
                whiteSpace: "normal",
                overflowWrap: "anywhere",
                verticalAlign: "bottom",
              },
            }}
          >
            <Table.Row>
              <Table.ColumnHeader width="7%">{t("test_cases.column.code", "Code")}</Table.ColumnHeader>
              <Table.ColumnHeader width="16%">{t("test_cases.column.title", "Title")}</Table.ColumnHeader>
              <Table.ColumnHeader width="18%">{t("test_cases.column.preconditions", "Preconditions")}</Table.ColumnHeader>
              <Table.ColumnHeader width="8%">{t("test_cases.column.project", "Project")}</Table.ColumnHeader>
              <Table.ColumnHeader width="10%">{t("test_cases.column.environment", "Environment")}</Table.ColumnHeader>
              <Table.ColumnHeader width="8%">{t("test_cases.column.last_result", "Last Result")}</Table.ColumnHeader>
              <Table.ColumnHeader width="9%">{t("test_cases.column.status", "Status")}</Table.ColumnHeader>
              <Table.ColumnHeader width="16%">{t("test_cases.column.result_and_attachments", "Result / Attachments")}</Table.ColumnHeader>
              <Table.ColumnHeader width="8%" textAlign="center">{t("test_cases.column.actions", "Actions")}</Table.ColumnHeader>
            </Table.Row>
            {/* Per-column filters */}
            <Table.Row>
              <Table.ColumnHeader py={1} px={1}>
                <Input
                  size="xs"
                  bg="bg.surface"
                  placeholder={t("test_cases.sheet_view.filter.contains", "Contains...")}
                  aria-label={t("test_cases.sheet_view.filter.code", "Filter by code")}
                  value={columnFilters.code}
                  onChange={(e) => setColumnFilter("code", e.target.value)}
                />
              </Table.ColumnHeader>
              <Table.ColumnHeader py={1} px={1}>
                <Input
                  size="xs"
                  bg="bg.surface"
                  placeholder={t("test_cases.sheet_view.filter.contains", "Contains...")}
                  aria-label={t("test_cases.sheet_view.filter.title", "Filter by title")}
                  value={columnFilters.title}
                  onChange={(e) => setColumnFilter("title", e.target.value)}
                />
              </Table.ColumnHeader>
              <Table.ColumnHeader py={1} px={1} />
              <Table.ColumnHeader py={1} px={1}>
                <select
                  style={filterSelectStyle}
                  aria-label={t("test_cases.sheet_view.filter.project", "Filter by project")}
                  value={columnFilters.project}
                  onChange={(e) => setColumnFilter("project", e.target.value)}
                >
                  <option value="">{t("common.all", "All")}</option>
                  {projectFilterOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </Table.ColumnHeader>
              <Table.ColumnHeader py={1} px={1}>
                <select
                  style={filterSelectStyle}
                  aria-label={t("test_cases.sheet_view.filter.environment", "Filter by environment")}
                  value={columnFilters.environment}
                  onChange={(e) => setColumnFilter("environment", e.target.value)}
                >
                  <option value="">{t("common.all", "All")}</option>
                  {environmentFilterOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </Table.ColumnHeader>
              <Table.ColumnHeader py={1} px={1}>
                <select
                  style={filterSelectStyle}
                  aria-label={t("test_cases.sheet_view.filter.last_result", "Filter by last result")}
                  value={columnFilters.lastResult}
                  onChange={(e) => setColumnFilter("lastResult", e.target.value)}
                >
                  <option value="">{t("common.all", "All")}</option>
                  {lastResultFilterOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </Table.ColumnHeader>
              {/* Status, Result / Attachments and Action are inputs, not data, so they are not filterable */}
              <Table.ColumnHeader colSpan={3} />
            </Table.Row>
          </Table.Header>

          <Table.Body>
            {filteredTestCases.length > 0 ? (
              filteredTestCases.map((tc, index) => {
                const isLast = index === filteredTestCases.length - 1;
                const rowBg = index % 2 === 0 ? "bg.surface" : "bg.canvas";
                return (
                  <TestCaseRow
                    key={rowKey(tc)}
                    ref={isLast ? lastElementRef : null}
                    tc={tc}
                    rowBg={rowBg}
                    lastResultState={lastResultByTestCase[lastResultKey(tc.test_plan_id, tc.id)]}
                    projectMap={projectMap}
                    environmentMap={environmentMap}
                    sheetStatuses={sheetStatuses}
                    setSheetStatuses={setSheetStatuses}
                    resultText={sheetResults[rowKey(tc)] ?? ""}
                    onResultChange={(result) => setRowResult(rowKey(tc), result)}
                    attachments={sheetAttachments[rowKey(tc)] ?? []}
                    onAttachmentsChange={(files) => tc.id && setRowAttachments(rowKey(tc), files)}
                    pendingExecution={pendingExecutions[rowKey(tc)]}
                    onViewDetails={() => setSelectedTestCaseForDetails(tc)}
                    onRecord={(status, resultText) => recordSheetResult(tc, status, resultText)}
                    executeMutation={executeSheetMutation}
                  />
                );
              })
            ) : (
              <Table.Row>
                <Table.Cell colSpan={9} textAlign="center" color="fg.muted" py={6}>
                  {isFiltering
                    ? t("test_cases.sheet_view.filter.no_matches", "No test cases match the filters.")
                    : t("test_cases.sheet_view.empty", "No test cases found.")}
                </Table.Cell>
              </Table.Row>
            )}

            {isFetchingNextPage && (
              <Table.Row>
                <Table.Cell colSpan={9} textAlign="center" py={3} color="fg.muted" fontSize="xs">
                  {t("test_cases.sheet_view.loading_more", "Loading more test cases...")}
                </Table.Cell>
              </Table.Row>
            )}
          </Table.Body>
        </Table.Root>
      </Box>

      {/* Drawer for details */}
      {selectedTestCaseForDetails && (
        <Box
          position="fixed"
          top={0}
          left={0}
          w="100vw"
          h="100vh"
          zIndex={1000}
          display="flex"
          justifyContent="flex-end"
          bg="blackAlpha.500"
          onClick={() => setSelectedTestCaseForDetails(null)}
        >
          <Box
            w="480px"
            bg="bg.panel"
            color="fg"
            borderLeft="1px solid"
            borderColor="border"
            h="full"
            p={6}
            boxShadow="xl"
            overflowY="auto"
            onClick={(e: React.MouseEvent) => e.stopPropagation()}
            display="flex"
            flexDirection="column"
            gap={4}
          >
            <Flex justify="space-between" align="center">
              <Heading size="sm">{t("test_cases.sheet_view.details_title", "Test Case Details")}</Heading>
              <Button
                size="xs"
                variant="ghost"
                onClick={() => setSelectedTestCaseForDetails(null)}
              >
                ✕
              </Button>
            </Flex>

            {/* Code & Title Header */}
            <Box>
              <Flex align="center" gap={2} mb={1}>
                {selectedTestCaseForDetails.code && (
                  <Badge variant="outline" colorPalette="gray" size="sm">
                    {selectedTestCaseForDetails.code}
                  </Badge>
                )}
                {(selectedTestCaseForDetails as any).kind && (
                  <Badge variant="solid" colorPalette="purple" size="sm">
                    {(selectedTestCaseForDetails as any).kind}
                  </Badge>
                )}
              </Flex>
              <Text fontWeight="semibold" fontSize="md" color="fg.heading">
                {selectedTestCaseForDetails.title}
              </Text>
            </Box>

            <Separator />

            {/* Metadata Properties Grid */}
            <Box display="grid" gridTemplateColumns="1fr 1fr" gap={3}>
              <Box>
                <Text fontWeight="bold" fontSize="xs" color="fg.muted">
                  {t("test_cases.column.project", "PROJECT").toUpperCase()}
                </Text>
                <Text fontSize="sm" color="fg">
                  {projectMap[selectedTestCaseForDetails.project_id ?? -1] ?? t("common.unknown", "Unknown")}
                </Text>
              </Box>

              <Box>
                <Text fontWeight="bold" fontSize="xs" color="fg.muted">
                  {t("test_cases.column.environment", "ENVIRONMENT").toUpperCase()}
                </Text>
                <Text fontSize="sm" color="fg">
                  {selectedTestCaseForDetails.environment_id && environmentMap[selectedTestCaseForDetails.environment_id]
                    ? environmentMap[selectedTestCaseForDetails.environment_id]
                    : t("test_cases.sheet_view.not_specified", "Not specified")}
                </Text>
              </Box>

              {(selectedTestCaseForDetails as any).status && (
                <Box>
                  <Text fontWeight="bold" fontSize="xs" color="fg.muted">
                    {t("test_cases.column.status", "STATUS").toUpperCase()}
                  </Text>
                  <Badge variant="subtle" colorPalette="blue" size="xs">
                    {(selectedTestCaseForDetails as any).status}
                  </Badge>
                </Box>
              )}

              {(selectedTestCaseForDetails as any).priority && (
                <Box>
                  <Text fontWeight="bold" fontSize="xs" color="fg.muted">
                    {t("test_cases.column.priority", "PRIORITY").toUpperCase()}
                  </Text>
                  <Badge variant="subtle" colorPalette="orange" size="xs">
                    {(selectedTestCaseForDetails as any).priority}
                  </Badge>
                </Box>
              )}
            </Box>

            {/* Tags */}
            {((selectedTestCaseForDetails as any).tags?.length ?? 0) > 0 && (
              <Box>
                <Text fontWeight="bold" fontSize="xs" color="fg.muted" mb={1}>
                  {t("test_cases.details.tags", "TAGS")}
                </Text>
                <Wrap gap={1}>
                  {(selectedTestCaseForDetails as any).tags.map((tag: string, idx: number) => (
                    <WrapItem key={idx}>
                      <Badge variant="subtle" colorPalette="teal" size="xs">
                        {tag}
                      </Badge>
                    </WrapItem>
                  ))}
                </Wrap>
              </Box>
            )}

            <Separator />

            {/* Description & Steps with Markdown Support */}
            <Box flex="1">
              <Text fontWeight="bold" fontSize="xs" color="fg.muted" mb={1}>
                {t("test_cases.sheet_view.description_and_steps", "DESCRIPTION & STEPS")}
              </Text>
              {selectedTestCaseForDetails.description ? (
                <Box color="fg" fontSize="sm">
                  <SharedChecklist
                    storageKey={descriptionChecklistKey(
                      currentUser?.user_id,
                      selectedTestCaseForDetails.id ?? "",
                    )}
                    markdown={selectedTestCaseForDetails.description}
                    readOnly={isLocked(selectedTestCaseForDetails)}
                  />
                </Box>
              ) : (
                <Text fontSize="sm" color="fg.muted">
                  {t("test_cases.sheet_view.no_steps", "No detailed steps provided.")}
                </Text>
              )}
            </Box>

            {/* Expected Result with Markdown Support */}
            {(selectedTestCaseForDetails as any).expected_result && (
              <Box>
                <Text fontWeight="bold" fontSize="xs" color="fg.muted" mb={1}>
                  {t("test_cases.details.expected_result", "EXPECTED RESULT")}
                </Text>
                <Box color="fg" fontSize="sm">
                  <ReactMarkdown remarkPlugins={[remarkGfm]}>
                    {(selectedTestCaseForDetails as any).expected_result}
                  </ReactMarkdown>
                </Box>
              </Box>
            )}

            <Button
              size="sm"
              variant="outline"
              mt="auto"
              onClick={() => setSelectedTestCaseForDetails(null)}
            >
              {t("test_cases.sheet_view.close", "Close")}
            </Button>
          </Box>
        </Box>
      )}
    </Box>
  );
}

// ---------------------------------------------
// A single editable sheet row
// ---------------------------------------------
interface TestCaseRowProps {
  tc: components["schemas"]["schema.AssignedTestCase"];
  rowBg: string;
  lastResultState?: string;
  projectMap: Record<number, string>;
  environmentMap: Record<number, string>;
  sheetStatuses: Record<string, "passed" | "failed">;
  setSheetStatuses: React.Dispatch<React.SetStateAction<Record<string, "passed" | "failed">>>;
  resultText: string;
  onResultChange: (result: string) => void;
  attachments: File[];
  onAttachmentsChange: (files: File[]) => void;
  pendingExecution?: PendingSheetExecution;
  onViewDetails: () => void;
  onRecord: (status: "passed" | "failed", resultText: string) => void;
  executeMutation: any;
}

const TestCaseRow = React.forwardRef<HTMLTableRowElement, TestCaseRowProps>(
  function TestCaseRow(
    {
      tc,
      rowBg,
      lastResultState,
      projectMap,
      environmentMap,
      sheetStatuses,
      setSheetStatuses,
      resultText,
      onResultChange,
      attachments,
      onAttachmentsChange,
      pendingExecution,
      onViewDetails,
      onRecord,
      executeMutation,
    },
    ref
  ) {
    const { t } = useTranslation();
    const locked = isLocked(tc);
    const hasResultText = resultText.trim().length > 0;
    const attachmentInputRef = useRef<HTMLInputElement | null>(null);
    const lockedReason = tc.is_test_plan_closed
      ? t("test_cases.sheet_view.locked_plan_closed", "This test plan is closed. Results can no longer be recorded.")
      : tc.is_closed
        ? t("test_cases.sheet_view.locked_closed", "This test case is closed. Results can no longer be recorded.")
        : t("test_cases.sheet_view.locked_draft", "Draft test cases can't be recorded until unmarked as draft.");

    return (
      <Table.Row
        ref={ref}
        bg={rowBg}
        color="fg"
        _hover={{ bg: "brand.subtle" }}
        opacity={tc.is_closed || tc.is_test_plan_closed ? 0.6 : 1}
      >
        {/* Code Column */}
        <Table.Cell border="1px solid" borderColor="border" py={1} px={2}>
          <Text fontWeight="medium" fontSize="xs" fontFamily="mono" whiteSpace="normal">
            {tc.code || `#${tc.id}`}
          </Text>
        </Table.Cell>

        {/* Title Column */}
        <Table.Cell border="1px solid" borderColor="border" py={1} px={2}>
          <Flex direction="column" gap={1} align="flex-start">
            <Text fontWeight="semibold" fontSize="xs" whiteSpace="normal" wordBreak="break-word">
              {tc.title}
            </Text>
            {(tc.is_draft || tc.is_closed) && (
              <Flex gap={1}>
                {tc.is_draft && (
                  <Badge colorPalette="warning" variant="subtle" size="xs">
                    {t("test_cases.sheet_view.draft", "Draft")}
                  </Badge>
                )}
                {tc.is_closed && (
                  <Badge colorPalette="gray" variant="subtle" size="xs">
                    {t("test_cases.sheet_view.closed", "Closed")}
                  </Badge>
                )}
              </Flex>
            )}
            <Button
              size="2xs"
              variant="ghost"
              colorPalette="brand"
              h="18px"
              px={1}
              onClick={onViewDetails}
            >
              {t("test_cases.sheet_view.view_steps", "View Details")}
            </Button>
          </Flex>
        </Table.Cell>

        {/* Preconditions Column */}
        <Table.Cell border="1px solid" borderColor="border" fontSize="xs" py={1} px={2}>
          {tc.preconditions || ""}
        </Table.Cell>

        <Table.Cell border="1px solid" borderColor="border" fontSize="xs" py={1} px={2}>
          {projectMap[tc.project_id ?? -1] ?? t("common.unknown", "Unknown")}
        </Table.Cell>

        <Table.Cell border="1px solid" borderColor="border" py={1} px={2}>
          <Badge
            variant="subtle"
            colorPalette="info"
            size="xs"
            whiteSpace="normal"
            h="auto"
            py={0.5}
            maxW="full"
          >
            {tc.environment_id && environmentMap[tc.environment_id]
              ? environmentMap[tc.environment_id]
              : t("test_cases.sheet_view.not_specified", "Not specified")}
          </Badge>
        </Table.Cell>

        {/* Last Result Column */}
        <Table.Cell border="1px solid" borderColor="border" py={1} px={2}>
          <Badge
            variant="solid"
            size="xs"
            whiteSpace="normal"
            h="auto"
            maxW="full"
            colorPalette={
              lastResultState?.toLowerCase().includes("pass")
                ? "green"
                : lastResultState?.toLowerCase().includes("fail")
                ? "red"
                : "gray"
            }
          >
            {lastResultState ? lastResultState.toUpperCase() : t("test_cases.sheet_view.no_run", "NO RUN")}
          </Badge>
        </Table.Cell>

        {/* Status Column */}
        <Table.Cell border="1px solid" borderColor="border" py={1} px={2}>
          <select
            style={selectStyle}
            value={sheetStatuses[rowKey(tc)] || ""}
            disabled={locked || Boolean(pendingExecution)}
            aria-label={t("test_cases.column.status", "Status")}
            title={locked ? lockedReason : undefined}
            onChange={(e: React.ChangeEvent<HTMLSelectElement>) =>
              setSheetStatuses({
                ...sheetStatuses,
                [rowKey(tc)]: e.target.value as "passed" | "failed",
              })
            }
          >
            <option value="">{t("test_cases.sheet_view.status_placeholder", "Status...")}</option>
            <option value="passed">{t("test_plans.filter.passed", "Passed")}</option>
            <option value="failed">{t("test_plans.filter.failed", "Failed")}</option>
          </select>
        </Table.Cell>

        {/* Result and Attachments Column */}
        <Table.Cell border="1px solid" borderColor="border" p={1}>
          <Textarea
            size="xs"
            placeholder={t("test_cases.sheet_view.result_label", "Observed behaviour (result)")}
            aria-label={t("test_cases.sheet_view.result_label", "Observed behaviour (result)")}
            aria-required="true"
            value={resultText}
            onChange={(e) => onResultChange(e.target.value)}
            disabled={locked || Boolean(pendingExecution)}
            rows={2}
            minH="42px"
            p={1.5}
            fontSize="12px"
            lineHeight="short"
            resize="vertical"
            w="100%"
          />
          <Flex align="center" gap={1} mt={1} wrap="wrap">
            <input
              ref={attachmentInputRef}
              type="file"
              multiple
              accept={ATTACHMENT_ACCEPT}
              hidden
              disabled={executeMutation.isPending || Boolean(pendingExecution)}
              onChange={(e) => {
                const picked = Array.from(e.currentTarget.files ?? []);
                // Add to the files already chosen, skipping the same file picked twice
                const merged = [...attachments];
                for (const file of picked) {
                  if (!merged.some((f) => f.name === file.name && f.size === file.size)) {
                    merged.push(file);
                  }
                }
                onAttachmentsChange(merged);
                // Allow picking the same file again after clearing
                e.currentTarget.value = "";
              }}
            />
            <Button
              size="2xs"
              variant="ghost"
              colorPalette="brand"
              h="18px"
              px={1}
              disabled={locked || executeMutation.isPending || Boolean(pendingExecution)}
              onClick={() => attachmentInputRef.current?.click()}
            >
              <IconPaperclip size={12} />
              {t("test_cases.sheet_view.attach", "Attach")}
            </Button>
            {attachments.length > 0 && (
              <>
                <Text
                  fontSize="2xs"
                  color="fg.muted"
                  truncate
                  maxW="140px"
                  title={attachments.map((f) => f.name).join(", ")}
                >
                  {attachments.length === 1
                    ? attachments[0].name
                    : t("test_cases.sheet_view.files_selected", "{{count}} files", {
                        count: attachments.length,
                      })}
                </Text>
                <Button
                  size="2xs"
                  variant="ghost"
                  h="18px"
                  minW="18px"
                  px={0}
                  aria-label={t("test_cases.sheet_view.clear_attachments", "Remove attachments")}
                  title={t("test_cases.sheet_view.clear_attachments", "Remove attachments")}
                  disabled={executeMutation.isPending || Boolean(pendingExecution)}
                  onClick={() => onAttachmentsChange([])}
                >
                  <IconX size={12} />
                </Button>
              </>
            )}
          </Flex>
        </Table.Cell>

        {/* Action Column */}
        <Table.Cell border="1px solid" borderColor="border" textAlign="center" py={1} px={1}>
          <Button
            size="2xs"
            colorPalette="brand"
            disabled={
              (locked && !pendingExecution) ||
              (!pendingExecution && (!sheetStatuses[rowKey(tc)] || !hasResultText))
            }
            title={locked && !pendingExecution ? lockedReason : undefined}
            loading={executeMutation.isPending}
            onClick={() => {
              const status = pendingExecution?.draft.status ?? sheetStatuses[rowKey(tc)];
              const draftResult = pendingExecution?.draft.resultText ?? resultText;
              if (status) {
                onRecord(status, draftResult);
              }
            }}
          >
            {pendingExecution
              ? t("test_cases.sheet_view.resume_run", "Resume existing run")
              : t("test_cases.sheet_view.record", "Record")}
          </Button>
          {pendingExecution && (
            <Text role="status" fontSize="2xs" color="fg.error" mt={1} wordBreak="break-all">
              {t(
                "test_cases.sheet_view.run_recovery_pending",
                "Run {{runId}} needs confirmation. Resume to check its saved result or retry it.",
                { runId: pendingExecution.runId },
              )}
            </Text>
          )}
        </Table.Cell>
      </Table.Row>
    );
  }
);