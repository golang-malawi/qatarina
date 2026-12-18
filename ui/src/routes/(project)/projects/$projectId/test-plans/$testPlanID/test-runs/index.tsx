import {
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  Badge,
  Box,
  Button,
  Card,
  CloseButton,
  Drawer,
  Flex,
  Grid,
  Heading,
  HStack,
  Input,
  InputGroup,
  Link,
  Portal,
  Separator,
  Stack,
  Text,
  Textarea,
  RadioGroup,
} from "@chakra-ui/react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createFileRoute, useLocation } from "@tanstack/react-router";
import {
  IconSearch,
  IconX,
  IconPaperclip,
  IconDownload,
  IconListDetails,
} from "@tabler/icons-react";
import {
  EmptyState,
  ErrorState,
  LoadingState,
} from "@/components/ui/page-states";
import { toaster } from "@/components/ui/toaster";
import { FilterSelect } from "@/components/ui/filter-select";
import { MarkdownChecklist } from "@/components/MarkdownChecklist";
import { TestCaseDetailsDrawer } from "@/components/TestCaseDetailsDrawer";
import { findTestCaseByIdQueryOptions } from "@/data/queries/test-cases";
import { useProjectQuery } from "@/services/ProjectService";
import { useTestPlanQuery } from "@/services/TestPlanService";
import type { components } from "@/lib/api/v1";
import { formatHumanDateTime } from "@/lib/date-time";
import {
  closeTestRun,
  getTestRunAttachments,
  getTestRunsByPlan,
  updateTestRun,
} from "@/services/TestRunService";
import { formatFileSize, getStoredFileUrl } from "@/lib/files";
import { isAwaitingReview } from "@/lib/test-runs";
import { invalidateTestPlanProgress } from "@/services/TestPlanService";
import $api from "@/lib/api/query";
import { useTranslation } from "react-i18next";
import { useProjectAccess } from "@/hooks/useProjectAccess";
import { useAuth } from "@/context/AuthContext";

type TestRunItem = components["schemas"]["schema.TestRunResponse"] & {
  latest_result_id?: string;
  attachment_count?: number;
  assigned_to_id?: number;
};
type TestPlanData = components["schemas"]["schema.TestPlanResponseItem"];
type ResultFilter = "all" | "passed" | "failed" | "pending";
type EditableResult = "passed" | "failed" | "";
// Awaiting review: a result was recorded but the plan owner has not closed the run yet
type ReviewFilter = "all" | "awaiting" | "reviewed";
const RESULT_FILTERS = ["passed", "failed", "pending"] as const;

// Anchor of the test runs list, the close dialog links to it as #test-runs
const TEST_RUNS_ANCHOR = "test-runs";

export const Route = createFileRoute(
  "/(project)/projects/$projectId/test-plans/$testPlanID/test-runs/"
)({
  // ?review=awaiting and ?result=pending let other pages link straight to the runs
  // waiting for review or for a result
  validateSearch: (
    search: Record<string, unknown>
  ): { review?: ReviewFilter; result?: ResultFilter } => {
    const { review, result } = search;
    return {
      ...(review === "awaiting" || review === "reviewed" ? { review } : {}),
      ...(RESULT_FILTERS.includes(result as (typeof RESULT_FILTERS)[number])
        ? { result: result as ResultFilter }
        : {}),
    };
  },
  component: TestPlanTestRunsPage,
});

function TestPlanTestRunsPage() {
  const { t } = useTranslation();
  const { user } = useAuth();
  const { projectId, testPlanID } = Route.useParams();
  // Closing a run takes the editor role
  const { can } = useProjectAccess(projectId);
  const canExecute = can("test_run.execute");

  const [searchTerm, setSearchTerm] = useState("");
  const [envFilter, setEnvFilter] = useState<number | "all">("all");
  const { review: reviewFilter = "all", result: resultFilter = "all" } = Route.useSearch();
  const navigate = Route.useNavigate();
  const setReviewFilter = (value: ReviewFilter) =>
    navigate({
      search: (prev) => ({ ...prev, review: value === "all" ? undefined : value }),
      replace: true,
    });
  const setResultFilter = (value: ResultFilter) =>
    navigate({
      search: (prev) => ({ ...prev, result: value === "all" ? undefined : value }),
      replace: true,
    });
  const [closingRunId, setClosingRunId] = useState<string | null>(null);
  const [runDetailsId, setRunDetailsId] = useState<string | null>(null);
  // The run whose test case is open in the details drawer
  const [detailsRun, setDetailsRun] = useState<TestRunItem | null>(null);
  const [editingRunId, setEditingRunId] = useState<string | null>(null);
  const [editingStatus, setEditingStatus] = useState<EditableResult>("");
  const [editingActual, setEditingActual] = useState("");
  const [editingNotes, setEditingNotes] = useState("");
  const [savingRunId, setSavingRunId] = useState<string | null>(null);
  const queryClient = useQueryClient();
  const { data: testPlan } = useTestPlanQuery(testPlanID) as {
    data: TestPlanData | undefined;
  };

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ["testRuns", testPlanID],
    queryFn: () => getTestRunsByPlan(testPlanID),
  });

  // Fetch environments for this project
  const { data: envData } = $api.useQuery(
    "get",
    "/v1/projects/{projectID}/environments",
    { params: { path: { projectID: projectId } } }
  );
  const environments = envData?.environments ?? [];

  const allRuns = useMemo(() => {
    const runs = data?.test_runs;
    return Array.isArray(runs) ? (runs as TestRunItem[]) : [];
  }, [data?.test_runs]);
  const runDetails =
    allRuns.find((run) => run.id === runDetailsId) ?? null;

  useEffect(() => {
    if (runDetailsId && !runDetails) {
      setRunDetailsId(null);
    }
  }, [runDetails, runDetailsId]);

  const filteredRuns = useMemo(() => {
    const term = searchTerm.trim().toLowerCase();
    return allRuns.filter((run) => {
      const runState = getResultState(run.result_state);
      const matchesFilter = resultFilter === "all" || runState === resultFilter;
      const matchesEnv =
        envFilter === "all" || run.environment_id === envFilter;
      const matchesReview =
        reviewFilter === "all" ||
        (reviewFilter === "awaiting" ? isAwaitingReview(run) : !!run.is_closed);
      if (!matchesFilter || !matchesEnv || !matchesReview) return false;
      if (!term) return true;
      const searchable = [
        run.id,
        run.code,
        run.test_case_title,
        run.actual_result,
        run.notes,
        run.executed_by,
        run.result_state,
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return searchable.includes(term);
    });
  }, [allRuns, resultFilter, envFilter, reviewFilter, searchTerm]);

  const closedRuns = allRuns.filter((run) => run.is_closed).length;
  const awaitingReviewRuns = allRuns.filter(isAwaitingReview).length;
  const resultCounts = { passed: 0, failed: 0, pending: 0 };
  allRuns.forEach((run) => {
    resultCounts[getResultState(run.result_state) as Exclude<ResultFilter, "all">] += 1;
  });

  const hasActiveFilters =
    searchTerm.trim() !== "" ||
    resultFilter !== "all" ||
    reviewFilter !== "all" ||
    envFilter !== "all";
  const clearFilters = () => {
    setSearchTerm("");
    setEnvFilter("all");
    // One navigation, so clearing one filter in the URL does not undo the other
    navigate({
      search: (prev) => ({ ...prev, review: undefined, result: undefined }),
      replace: true,
    });
  };

  // The list sits below the plan header, so scroll to it once it has loaded
  const { hash } = useLocation();
  useEffect(() => {
    if (!isLoading && hash === TEST_RUNS_ANCHOR) {
      document.getElementById(TEST_RUNS_ANCHOR)?.scrollIntoView({ behavior: "smooth", block: "start" });
    }
  }, [isLoading, hash]);

  if (isLoading) return <LoadingState label={t("test_plans.loading")} />;
  if (error) return <ErrorState title={t("test_plans.error")} />;

  const handleClose = async (runId: string) => {
    try {
      setClosingRunId(runId);
      await closeTestRun(runId);
      toaster.success({ title: t("test_plans.close_run.success") });
      await refetch();
      // A closed run moves its test case from awaiting review to reviewed
      invalidateTestPlanProgress(queryClient, testPlanID);
    } catch (closeError) {
      console.error("Failed to close test run", closeError);
      toaster.error({ title: t("test_plans.close_run.error") });
    } finally {
      setClosingRunId(null);
    }
  };

  const startEditing = (run: TestRunItem) => {
    if (savingRunId !== null) return;
    setEditingRunId(run.id ?? null);
    const status = getResultState(run.result_state);
    setEditingStatus(status === "failed" ? "failed" : status === "passed" ? "passed" : "");
    setEditingActual(run.actual_result ?? "");
    setEditingNotes(run.notes ?? "");
  };

  const handleUpdate = async (run: TestRunItem) => {
    if (!run.id) return;
    try {
      setSavingRunId(run.id);
      await updateTestRun(run.id, {
        ...(editingStatus ? { result_state: editingStatus } : {}),
        actual_result: editingActual,
        notes: editingNotes,
      });
      toaster.success({ title: t("test_plans.runs.edit_saved") });
      setEditingRunId((current) => current === run.id ? null : current);
      await refetch();
      invalidateTestPlanProgress(queryClient, testPlanID);
    } catch (updateError) {
      console.error("Failed to update test run", updateError);
      toaster.error({ title: t("test_plans.runs.edit_error") });
    } finally {
      setSavingRunId((current) => current === run.id ? null : current);
    }
  };

  return (
    <Box w="full" id={TEST_RUNS_ANCHOR} scrollMarginTop="4">
      <Card.Root border="sm" borderColor="border.subtle" bg="bg.surface" mb={5}>
        <Card.Body p={{ base: 4, md: 6 }}>
          <Stack gap={2}>
            <Heading size="lg" color="fg.heading">
              {t("test_plans.runs")}
            </Heading>
            <Text color="fg.subtle">{t("test_plans.runs_description")}</Text>
            {/* Each count is also a shortcut that filters the list to it */}
            <HStack gap={2} flexWrap="wrap">
              <SummaryBadge colorPalette="brand" onClick={clearFilters}>
                {allRuns.length} {t("test_plans.runs.total")}
              </SummaryBadge>
              <SummaryBadge
                colorPalette="green"
                active={resultFilter === "passed"}
                onClick={() => setResultFilter("passed")}
              >
                {resultCounts.passed} {t("test_plans.runs.passed")}
              </SummaryBadge>
              <SummaryBadge
                colorPalette="red"
                active={resultFilter === "failed"}
                onClick={() => setResultFilter("failed")}
              >
                {resultCounts.failed} {t("test_plans.runs.failed")}
              </SummaryBadge>
              <SummaryBadge
                colorPalette="orange"
                active={reviewFilter === "awaiting"}
                onClick={() => setReviewFilter("awaiting")}
              >
                {awaitingReviewRuns} {t("test_plans.runs.awaiting_review")}
              </SummaryBadge>
              <SummaryBadge
                colorPalette="gray"
                active={reviewFilter === "reviewed"}
                onClick={() => setReviewFilter("reviewed")}
              >
                {closedRuns} {t("test_plans.runs.reviewed")}
              </SummaryBadge>
            </HStack>
          </Stack>
        </Card.Body>
      </Card.Root>

      <Card.Root border="sm" borderColor="border.subtle" bg="bg.surface" mb={5}>
        <Card.Body p={4}>
          <Flex gap={2} wrap="wrap" align="center">
            <InputGroup
              startElement={<IconSearch size={16} />}
              flex="1"
              minW={{ base: "full", md: "64" }}
            >
              <Input
                size="sm"
                value={searchTerm}
                onChange={(event) => setSearchTerm(event.target.value)}
                placeholder={t("test_plans.search_runs")}
              />
            </InputGroup>
            <FilterSelect
              label={t("test_plans.filter.result")}
              allLabel={t("test_plans.filter.all_results")}
              value={resultFilter === "all" ? "" : resultFilter}
              options={RESULT_FILTERS.map((value) => ({
                value,
                label: `${t(`test_plans.filter.${value}`)} (${resultCounts[value]})`,
              }))}
              onChange={(value) => setResultFilter((value || "all") as ResultFilter)}
            />
            <FilterSelect
              label={t("test_plans.review_filter.label")}
              allLabel={t("test_plans.review_filter.all")}
              value={reviewFilter === "all" ? "" : reviewFilter}
              options={[
                {
                  value: "awaiting",
                  label: `${t("test_plans.review_filter.awaiting")} (${awaitingReviewRuns})`,
                },
                {
                  value: "reviewed",
                  label: `${t("test_plans.review_filter.reviewed")} (${closedRuns})`,
                },
              ]}
              onChange={(value) => setReviewFilter((value || "all") as ReviewFilter)}
            />
            {environments.length > 0 && (
              <FilterSelect
                label={t("test_plans.filter.environment")}
                allLabel={t("test_plans.all_envs")}
                value={envFilter === "all" ? "" : String(envFilter)}
                options={environments.map((env) => ({
                  value: String(env.id),
                  label: env.name,
                }))}
                onChange={(value) => setEnvFilter(value ? Number(value) : "all")}
              />
            )}
            {hasActiveFilters && (
              <Button size="sm" variant="ghost" onClick={clearFilters}>
                <IconX size={16} />
                {t("test_plans.filter.clear")}
              </Button>
            )}
          </Flex>
        </Card.Body>
      </Card.Root>

      {allRuns.length === 0 ? (
        <EmptyState
          title={t("test_plans.empty_runs")}
          description={t("test_plans.empty_runs_description")}
        />
      ) : filteredRuns.length === 0 ? (
        <EmptyState
          title={t("test_plans.no_match_runs")}
          description={t("test_plans.no_match_runs_description")}
        />
      ) : (
        <Stack gap={4}>
          {filteredRuns.map((run, index) => {
            const runStatus = getResultState(run.result_state);
            const runLabel =
              run.test_case_title?.trim() || `Test Run ${index + 1}`;
            const runId = run.id ?? "";
            const submittedByCurrentUser =
              Number(user?.user_id) > 0 &&
              Number(run.tested_by_id) === Number(user?.user_id);
            const assignedToCurrentUser =
              Number(user?.user_id) > 0 &&
              Number(run.assigned_to_id) === Number(user?.user_id);
            const canEdit = canExecute || submittedByCurrentUser || assignedToCurrentUser;

            return (
              <Card.Root
                key={run.id ?? `${runLabel}-${index}`}
                border="sm"
                borderColor="border.subtle"
                bg="bg.surface"
                shadow="sm"
              >
                <Card.Body p={5}>
                  <Stack gap={4}>
                    <Flex
                      direction={{ base: "column", md: "row" }}
                      justify="space-between"
                      align={{ base: "start", md: "center" }}
                      gap={3}
                    >
                      <Stack gap={1}>
                        <Heading size="md" color="fg.heading">
                          {runLabel}
                        </Heading>
                        {run.code && (
                          <Text fontSize="sm" color="fg.subtle">
                            Code: {run.code}
                          </Text>
                        )}
                      </Stack>

                      <HStack gap={2} flexWrap="wrap">
                        <Badge
                          colorPalette={getResultColor(runStatus)}
                          variant="subtle"
                        >
                          {runStatus.toUpperCase()}
                        </Badge>
                        <Badge
                          colorPalette={run.is_closed ? "gray" : "orange"}
                          variant="subtle"
                        >
                          {run.is_closed
                            ? t("test_plans.runs.reviewed")
                            : isAwaitingReview(run)
                              ? t("test_plans.runs.awaiting_review")
                              : t("test_plans.runs.open")}
                        </Badge>
                        {run.attachment_count ? (
                          <Badge colorPalette="blue" variant="subtle">
                            <Flex align="center" gap={1}>
                              <IconPaperclip size={14} />
                              {run.attachment_count} attachment
                              {run.attachment_count > 1 ? "s" : ""}
                            </Flex>
                          </Badge>
                        ) : null}
                        {runId && (
                          <Badge colorPalette="blue" variant="outline">
                            ID: {runId}
                          </Badge>
                        )}
                        {canEdit && savingRunId === null && editingRunId !== runId && (
                          <Button
                            size="xs"
                            variant="outline"
                            onClick={() => startEditing(run)}
                          >
                            {t("test_plans.runs.edit")}
                          </Button>
                        )}
                      </HStack>
                    </Flex>

                    <HStack gap={2} flexWrap="wrap">
                      {runId && (
                        <Button
                          size="sm"
                          variant="outline"
                          colorPalette="brand"
                          onClick={() => setRunDetailsId(runId)}
                        >
                          <IconListDetails />
                          {t("test_plans.runs.view_details", "View details")}
                        </Button>
                      )}
                      {run.test_case_id && (
                        <Button
                          size="sm"
                          variant="outline"
                          colorPalette="brand"
                          onClick={() => setDetailsRun(run)}
                        >
                          <IconListDetails />
                          {t("test_plans.runs.view_test_case", "View current test case")}
                        </Button>
                      )}
                    </HStack>

                    <Grid
                      templateColumns={{
                        base: "1fr",
                        md: "repeat(2, minmax(0, 1fr))",
                      }}
                      gap={4}
                    >
                      <DetailItem label={t("test_plans.detail.executed_by")} value={run.executed_by} />
                      <DetailItem
                        label={t("test_plans.detail.tested_on")}
                        value={formatHumanDateTime(run.tested_on, {
                          fallback: t("test_plans.not_recorded"),
                        })}
                      />
                      <DetailItem
                        label={t("test_plans.detail.expected_result")}
                        value={run.expected_result}
                        markdown
                      />
                      <DetailItem
                        label={t("test_plans.detail.actual_result")}
                        value={run.actual_result}
                        markdown
                      />
                      <DetailItem
                        label={t("test_plans.detail.environment")}
                        value={
                          environments.find((e) => e.id === run.environment_id)?.name ||
                          t("test_plans.not_available")
                        }
                      />
                    </Grid>

                    {run.notes?.trim() && (
                      <DetailItem
                        label={t("test_plans.detail.notes")}
                        value={run.notes}
                        markdown
                      />
                    )}

                    <Separator />

                    <AttachmentSection
                      latestResultId={run.latest_result_id}
                      attachmentCount={run.attachment_count}
                    />

                    {canEdit && editingRunId === runId && (
                      <Stack
                        gap={3}
                        p={4}
                        borderWidth="1px"
                        borderColor="border.subtle"
                        borderRadius="md"
                      >
                        <Text fontWeight="semibold">{t("test_plans.runs.edit")}</Text>
                        <RadioGroup.Root
                          value={editingStatus}
                          onValueChange={(details) =>
                            setEditingStatus(details.value as EditableResult)
                          }
                        >
                          <HStack gap={4}>
                            {(["passed", "failed"] as const).map((status) => (
                              <RadioGroup.Item key={status} value={status}>
                                <RadioGroup.ItemHiddenInput />
                                <RadioGroup.ItemIndicator />
                                <RadioGroup.ItemText>
                                  {t(`test_plans.filter.${status}`)}
                                </RadioGroup.ItemText>
                              </RadioGroup.Item>
                            ))}
                          </HStack>
                        </RadioGroup.Root>
                        <Stack gap={1}>
                          <Text fontSize="sm" fontWeight="medium">
                            {t("test_plans.detail.actual_result")}
                          </Text>
                          <Textarea
                            value={editingActual}
                            onChange={(event) => setEditingActual(event.target.value)}
                            rows={4}
                          />
                        </Stack>
                        <Stack gap={1}>
                          <Text fontSize="sm" fontWeight="medium">
                            {t("test_plans.detail.notes")}
                          </Text>
                          <Textarea
                            value={editingNotes}
                            onChange={(event) => setEditingNotes(event.target.value)}
                            rows={3}
                          />
                        </Stack>
                        <HStack>
                          <Button
                            size="sm"
                            colorPalette="brand"
                            loading={savingRunId === runId}
                            onClick={() => handleUpdate(run)}
                          >
                            {t("common.save")}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => setEditingRunId(null)}
                          >
                            {t("common.cancel")}
                          </Button>
                        </HStack>
                      </Stack>
                    )}

                    {canExecute && !run.is_closed && runId && (
                      <Button
                        alignSelf="start"
                        size="sm"
                        variant="outline"
                        colorPalette="red"
                        loading={closingRunId === runId}
                        onClick={() => handleClose(runId)}
                      >
                        <IconX />
                        {t("test_plans.close_run")}
                      </Button>
                    )}
                  </Stack>
                </Card.Body>
              </Card.Root>
            );
          })}
        </Stack>
      )}

      {runDetails && (
        <TestRunDetailsDrawer
          run={runDetails}
          environmentName={
            environments.find((e) => e.id === runDetails.environment_id)?.name
          }
          onClose={() => setRunDetailsId(null)}
        />
      )}

      {detailsRun?.test_case_id && (
        <RunTestCaseDetailsDrawer
          key={`${detailsRun.id}:${detailsRun.test_case_id}`}
          testCaseId={detailsRun.test_case_id}
          projectId={projectId}
          planEnvironmentName={
            testPlan?.environment_id !== undefined
              ? environments.find((environment) => environment.id === testPlan.environment_id)?.name
              : undefined
          }
          onClose={() => setDetailsRun(null)}
        />
      )}
    </Box>
  );
}

function RunTestCaseDetailsDrawer({
  testCaseId,
  projectId,
  planEnvironmentName,
  onClose,
}: {
  testCaseId: string;
  projectId: string;
  planEnvironmentName?: string;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const { user } = useAuth();
  const viewerId = user?.user_id;
  const {
    data: testCase,
    isLoading,
    isFetching,
    isError,
    isFetchedAfterMount,
  } = useQuery({
    ...findTestCaseByIdQueryOptions(testCaseId, viewerId),
    enabled: viewerId !== undefined,
    refetchOnMount: "always",
  });
  const { data: caseProject } = useProjectQuery(
    testCase?.project_id !== undefined ? String(testCase.project_id) : projectId,
  );
  const hasAuthorizedTestCase =
    viewerId !== undefined &&
    isFetchedAfterMount &&
    !isFetching &&
    !isError &&
    testCase !== undefined;

  return (
    <TestCaseDetailsDrawer
      testCase={hasAuthorizedTestCase ? testCase : undefined}
      isLoading={isLoading || isFetching || viewerId === undefined}
      isError={isError || (isFetchedAfterMount && !testCase)}
      projectName={
        testCase?.project_id !== undefined && caseProject?.id === testCase.project_id
          ? caseProject.title
          : undefined
      }
      environmentName={planEnvironmentName}
      environmentLabel={t("test_plans.detail.plan_environment", "Plan Environment")}
      showEnvironmentWhenUnavailable={false}
      expectedResultUnavailable
      isCurrentTestCase
      onClose={onClose}
    />
  );
}

function TestRunDetailsDrawer({
  run,
  environmentName,
  onClose,
}: {
  run: TestRunItem;
  environmentName?: string;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const runStatus = getResultState(run.result_state);

  return (
    <Drawer.Root
      open
      onOpenChange={(details) => {
        if (!details.open) onClose();
      }}
      placement="end"
      size="md"
    >
      <Portal>
        <Drawer.Backdrop />
        <Drawer.Positioner>
          <Drawer.Content
            bg="bg.panel"
            color="fg"
            borderLeft="1px solid"
            borderColor="border"
            h="full"
            boxShadow="xl"
            display="flex"
            flexDirection="column"
          >
            <Drawer.Header px={6} pt={6} pb={2}>
              <Flex justify="space-between" align="center" w="full">
                <Drawer.Title fontSize="sm" fontWeight="semibold">
                  {t("test_plans.runs.details_title", "Test Run Details")}
                </Drawer.Title>
                <Drawer.CloseTrigger asChild>
                  <CloseButton
                    size="sm"
                    aria-label={t("common.close", "Close")}
                  />
                </Drawer.CloseTrigger>
              </Flex>
            </Drawer.Header>
            <Drawer.Body
              px={6}
              py={4}
              display="flex"
              flexDirection="column"
              gap={4}
            >
              <Box>
                <Text fontWeight="semibold" fontSize="md" color="fg.heading">
                  {run.test_case_title || t("test_plans.runs.title", "Test Run")}
                </Text>
                {run.code && (
                  <Text fontSize="sm" color="fg.subtle">
                    {run.code}
                  </Text>
                )}
              </Box>

              <Flex gap={2} wrap="wrap">
                <Badge colorPalette={getResultColor(runStatus)} variant="subtle">
                  {runStatus.toUpperCase()}
                </Badge>
                <Badge colorPalette={run.is_closed ? "gray" : "orange"} variant="subtle">
                  {run.is_closed
                    ? t("test_plans.runs.reviewed")
                    : isAwaitingReview(run)
                      ? t("test_plans.runs.awaiting_review")
                      : t("test_plans.runs.open")}
                </Badge>
                {run.id && (
                  <Badge colorPalette="blue" variant="outline">
                    ID: {run.id}
                  </Badge>
                )}
              </Flex>

              <Separator />

              <Grid
                templateColumns={{ base: "1fr", md: "repeat(2, minmax(0, 1fr))" }}
                gap={4}
              >
                <DetailItem label={t("test_plans.detail.executed_by")} value={run.executed_by} />
                <DetailItem
                  label={t("test_plans.detail.tested_on")}
                  value={formatHumanDateTime(run.tested_on, {
                    fallback: t("test_plans.not_recorded"),
                  })}
                />
                <DetailItem
                  label={t("test_plans.detail.expected_result")}
                  value={run.expected_result}
                  markdown
                />
                <DetailItem
                  label={t("test_plans.detail.actual_result")}
                  value={run.actual_result}
                  markdown
                />
                <DetailItem
                  label={t("test_plans.detail.run_environment", "Run Environment")}
                  value={environmentName || t("test_plans.not_available")}
                />
              </Grid>

              <Separator />

              <Stack gap={2}>
                <Text fontSize="xs" color="fg.subtle">
                  {t("test_plans.detail.notes")}
                </Text>
                {run.notes?.trim() ? (
                  <MarkdownChecklist markdown={run.notes.trim()} />
                ) : (
                  <Text color="fg.default">{t("test_plans.no_notes")}</Text>
                )}
              </Stack>

              <AttachmentSection
                latestResultId={run.latest_result_id}
                attachmentCount={run.attachment_count}
              />
            </Drawer.Body>
          </Drawer.Content>
        </Drawer.Positioner>
      </Portal>
    </Drawer.Root>
  );
}

function AttachmentSection({
  latestResultId,
  attachmentCount,
}: {
  latestResultId?: string;
  attachmentCount?: number;
}) {
  const { t } = useTranslation();
  const [isOpen, setIsOpen] = useState(false);
  const {
    data: attachments = [],
    isLoading,
  } = useQuery({
    queryKey: ["testRunAttachments", latestResultId],
    queryFn: () =>
      latestResultId ? getTestRunAttachments(latestResultId) : Promise.resolve([]),
    enabled: isOpen && Boolean(latestResultId),
  });

  if (!latestResultId) {
    return null;
  }

  return (
    <Box>
      <Flex align="center" gap={3}>
        <Badge colorPalette="blue" variant="subtle">
          <Flex align="center" gap={1}>
            <IconPaperclip size={14} />
            {attachmentCount ?? 0} attachment{(attachmentCount ?? 0) === 1 ? "" : "s"}
          </Flex>
        </Badge>
        <Button
          size="xs"
          variant="outline"
          colorPalette="brand"
          onClick={() => setIsOpen((prev) => !prev)}
          disabled={attachmentCount === 0}
        >
          {isOpen ? "Hide attachments" : "View attachments"}
        </Button>
      </Flex>
      {isOpen && (
        <Box mt={3} pl={2}>
          {isLoading ? (
            <Text fontSize="sm" color="fg.subtle">
              Loading attachments...
            </Text>
          ) : attachments.length === 0 ? (
            <Text fontSize="sm" color="fg.subtle">
              No attachments available.
            </Text>
          ) : (
            <Stack gap={2}>
              {attachments.map((attachment) => (
                <Flex key={attachment.id} align="center" gap={2}>
                  <IconPaperclip size={16} />
                  <Link
                    href={getStoredFileUrl(attachment.storage_url)}
                    target="_blank"
                    rel="noreferrer"
                    fontWeight="medium"
                  >
                    {attachment.file_name}
                  </Link>
                  <Text fontSize="xs" color="fg.subtle">
                    {formatFileSize(attachment.file_size)}
                  </Text>
                  <Button asChild size="xs" variant="ghost" colorPalette="brand">
                    <a
                      href={getStoredFileUrl(attachment.storage_url, attachment.file_name)}
                      download={attachment.file_name}
                    >
                      <IconDownload size={14} />
                      {t("test_plans.runs.download_attachment")}
                    </a>
                  </Button>
                </Flex>
              ))}
            </Stack>
          )}
        </Box>
      )}
    </Box>
  );
}

function SummaryBadge({
  colorPalette,
  active = false,
  onClick,
  children,
}: {
  colorPalette: string;
  active?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Badge asChild colorPalette={colorPalette} variant={active ? "solid" : "subtle"}>
      <button type="button" onClick={onClick} style={{ cursor: "pointer" }}>
        {children}
      </button>
    </Badge>
  );
}

function getResultState(resultState?: string): ResultFilter {
  const normalized = (resultState ?? "").toLowerCase();
  if (normalized.includes("pass")) return "passed";
  if (normalized.includes("fail")) return "failed";
  if (normalized.includes("pending")) return "pending";
  return "pending";
}

function getResultColor(state: ResultFilter) {
  switch (state) {
    case "passed":
      return "green";
    case "failed":
      return "red";
    default:
      return "orange";
  }
}

function DetailItem({
  label,
  value,
  markdown = false,
}: {
  label: string;
  value?: string;
  /** Render the value as GitHub-flavoured markdown (read-only checklists) */
  markdown?: boolean;
}) {
  const { t } = useTranslation();
  const content = value?.trim();
  return (
    <Stack gap={1} minW={0}>
      <Text fontSize="xs" color="fg.subtle">
        {label}
      </Text>
      {markdown && content ? (
        <MarkdownChecklist markdown={content} />
      ) : (
        <Text color="fg.default">{content || t("test_plans.not_available")}</Text>
      )}
    </Stack>
  );
}