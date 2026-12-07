import {
  PRIORITY_OPTIONS,
  PRIORITY_STYLES,
  type PriorityLevel,
} from "@/common/constants/priority";
import { createFileRoute, Link } from "@tanstack/react-router";
import {
  Badge,
  Button,
  Box,
  Flex,
  Heading,
  Table,
  Tabs,
  Text,
  Menu,
  CheckboxGroup,
  Checkbox,
  Fieldset,
  For,
  Select,
  Input,
  createListCollection,
  Stack,
} from "@chakra-ui/react";
import { IconList, IconListDetails, IconSnowflake } from "@tabler/icons-react";
import { useQueryClient } from "@tanstack/react-query";
import React, { useRef, useState } from "react";
import type { components } from "@/lib/api/v1";
import { Toaster, toaster } from "@/components/ui/toaster";
import {
  AllRowsSelection,
  AppDataTable,
  AppTableColumn,
  AppTableRowAction,
} from "@/components/ui/app-data-table";
import { AppDialog } from "@/components/ui/app-dialog";
import SelectFeatureModule from "@/components/form/SelectFeatureModule";
import { useFrozenModules } from "@/services/ModuleService";
import {
  TestCaseListQueryParams,
  testCasesByProjectIdQueryOptions,
} from "@/data/queries/test-cases";
import { LuEye, LuGitBranch, LuPencil, LuArrowRightLeft } from "react-icons/lu";
import {
  useClosedTestCasesQuery,
  useFailingTestCasesQuery,
  useScheduledTestCasesQuery,
  importTestCasesFromFile,
  useBlockedTestCasesQuery,
  useSuggestedTestCasesQuery,
  approveSuggestedTestCase,
  rejectSuggestedTestCase,
  branchTestCase,
  markTestCaseAsDraft,
  unMarkTestCaseAsDraft,
  deleteTestCase,
  transferTestCase,
  exportTestCasesToFile,
  bulkDeleteTestCases,
  bulkTransferTestCases,
  findSelectionDrafts,
  type ExportFileFormat,
  type SelectionDrafts,
  type TestCaseSelection,
} from "@/services/TestCaseService";
import { DraftsSkippedDialog } from "@/components/DraftsSkippedDialog";
import {
  useProjectTestPlansQuery,
  assignTestersToTestPlan,
  openTestPlans,
} from "@/services/TestPlanService";
import { useUsersQuery } from "@/services/UserService";
import { useProjectTestersQuery } from "@/services/TesterService";
import { useTranslation } from "react-i18next";
import { useProjectAccess } from "@/hooks/useProjectAccess";
import type { Permission } from "@/services/ProjectAccessService";
import { useNavigate } from "@tanstack/react-router";
import { useProjectsQuery } from "@/services/ProjectService";

export const Route = createFileRoute(
  "/(project)/projects/$projectId/test-cases/",
)({
  component: ListProjectTestCases,
});

type TestCase = components["schemas"]["schema.TestCaseResponse"];

type TestCaseListResponse =
  components["schemas"]["schema.TestCaseListResponse"];

// Stable reference: an inline getRowId re-creates selection on every render
const getTestCaseRowId = (row: TestCase) => String(row.id);

// The permission each row action needs; view needs none beyond seeing the project
const rowActionPermission: Record<string, Permission> = {
  edit: "test_case.update",
  branch: "test_case.create",
  transfer: "test_case.update",
  "toggle-draft": "test_case.update",
  use: "test_plan.update",
  delete: "test_case.delete",
};

export default function ListProjectTestCases() {
  const { projectId } = Route.useParams();
  const { can } = useProjectAccess(projectId);
  // Viewers can only view; deleting takes an admin, the rest an editor
  const allowedRowActions = (actions: AppTableRowAction<TestCase>[]) =>
    actions.filter((a) => {
      const needs = a.name ? rowActionPermission[a.name] : undefined;
      return !needs || can(needs);
    });
  const { t } = useTranslation();
  const navigate = useNavigate();
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const queryClient = useQueryClient();
  const [moduleFilter, setModuleFilter] = useState<string>("");
  const [selectedRows, setSelectedRows] = useState<TestCase[]>([]);
  const [rowSelection, setRowSelection] = useState<Record<string, boolean>>({});
  // Set when "Select all" is used: the backend resolves which test cases that covers
  const [allSelection, setAllSelection] = useState<AllRowsSelection | null>(null);
  const selectedCount = allSelection
    ? allSelection.total - allSelection.excludedIds.length
    : selectedRows.length;
  // What the bulk actions act on; "Select all" is resolved by the backend
  const buildSelection = (): TestCaseSelection =>
    allSelection
      ? {
          project_id: Number(projectId),
          select_all: true,
          // Same filter the list was showing when "Select all" was used
          search: moduleFilter || allSelection.search,
          excluded_test_case_ids: allSelection.excludedIds,
        }
      : {
          project_id: Number(projectId),
          test_case_ids: selectedRows.filter((row) => row.id).map((row) => String(row.id)),
        };
  const clearSelection = () => {
    setSelectedRows([]);
    setRowSelection({});
    setAllSelection(null);
  };
  const [bulkAssignOpen, setBulkAssignOpen] = useState(false);
  const [bulkAssignStep, setBulkAssignStep] = useState<"plan" | "users">("plan");
  const [selectedTestPlans, setSelectedTestPlans] = useState<string[]>([]);
  const [bulkSelectedUsers, setBulkSelectedUsers] = useState<string[]>([]);
  // Drafts in the selection waiting for the user to confirm they will be skipped
  const [pendingDrafts, setPendingDrafts] = useState<SelectionDrafts | null>(null);
  // Drafts left out of the bulk assignment, since drafts cannot be assigned to testers
  const [skippedDraftIds, setSkippedDraftIds] = useState<string[]>([]);
  const assignCount = Math.max(0, selectedCount - skippedDraftIds.length);
  const [transferModalOpen, setTransferModalOpen] = useState(false);
  const [targetProjectId, setTargetProjectId] = useState<string>("");
  const [targetFeatureOrModule, setTargetFeatureOrModule] = useState<string>("");
  const [testCaseToTransfer, setTestCaseToTransfer] = useState<TestCase | null>(null);
  const [projectSearchQuery, setProjectSearchQuery] = useState<string>("");
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false);
  const [bulkDeleting, setBulkDeleting] = useState(false);
  const [exportModalOpen, setExportModalOpen] = useState(false);
  const [exportFileName, setExportFileName] = useState<string>("");
  const [exportFileFormat, setExportFileFormat] = useState<ExportFileFormat>("XLSX");
  const [exporting, setExporting] = useState(false);
  const { isFrozen } = useFrozenModules(projectId);

  const queryFactory = React.useCallback(
    ({
      page,
      pageSize,
      sortBy,
      sortOrder,
      search,
    }: TestCaseListQueryParams) => ({
      ...testCasesByProjectIdQueryOptions(projectId, {
        page,
        pageSize,
        sortBy,
        sortOrder,
        search: moduleFilter || search,
      }),
      enabled: !!projectId,
    }),
    [projectId, moduleFilter],
  );

  const { data: usersData } = useUsersQuery();
  // Only testers assigned to this project can be assigned its test cases
  const { data: projectTestersData } = useProjectTestersQuery(Number(projectId));
  const projectTesters = projectTestersData?.testers ?? [];
  const { data: testPlansData } = useProjectTestPlansQuery(projectId);
  const { data: projectsData } = useProjectsQuery();

  const projectsList = Array.isArray(projectsData)
    ? projectsData
    : (projectsData as any)?.projects ?? (projectsData as any)?.data ?? [];
 
  const userMap = Object.fromEntries(
    (usersData?.users ?? []).map((u: any) => [u.id, u.displayName]),
  );

  const fileFormatCollection = React.useMemo(
    () =>
      createListCollection({
        items: [
          { label: "CSV (.csv)", value: "CSV" },
          { label: "Excel (.xlsx)", value: "XLSX" },
          { label: "JSON (.json)", value: "JSON" },
        ],
      }),
    [],
  );

  const columns: AppTableColumn<TestCase>[] = [
    { key: "code", header: t("test_cases.column.code"), sortKey: "code" },
    {
      key: "title",
      header: t("test_cases.column.title"),
      sortKey: "title",
      cell: (value, row) => (
        <Flex align="center" gap={2} wrap="wrap">
          <Text>{String(value ?? "")}</Text>
          {isFrozen(row.feature_or_module) && (
            <Badge
              colorPalette="blue"
              variant="outline"
              title={t("test_cases.frozen_module_hint")}
            >
              <IconSnowflake size={12} />
              {t("test_cases.frozen_module")}
            </Badge>
          )}
        </Flex>
      ),
    },
    { key: "kind", header: t("test_cases.column.kind"), sortKey: "kind" },
    {
      key: "priority",
      header: "Priority",
      type: "enum",
      enumOptions: {
        map: Object.fromEntries(
          PRIORITY_OPTIONS.map(({ value, label }) => [
            value,
            { label, ...PRIORITY_STYLES[value as PriorityLevel] },
          ]),
        ),
      },
      align: "center",
      width: "110px",
    },
    {
      key: "is_draft",
      header: t("test_cases.column.draft"),
      type: "enum",
      sortKey: "is_draft",
      enumOptions: {
        map: {
          true: {
            label: t("test_cases.status.draft"),
            colorPalette: "orange",
          },
          false: {
            label: t("test_cases.status.active"),
            colorPalette: "green",
          },
        },
      },
      align: "center",
      width: "120px",
    },
    {
      key: "created_at",
      header: t("test_cases.column.created"),
      type: "date",
      sortKey: "created_at",
      align: "end",
      width: "140px",
    },
  ];

  const handleImportClick = () => {
    fileInputRef.current?.click();
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    try {
      const response = await importTestCasesFromFile(projectId, file);
      const msg = response.message;

      let toastType: "success" | "warning" | "info" = "success";
      let title = "Import result";

      if (msg.startsWith("Imported 0")) {
        toastType = "warning";
        title = "No new test cases imported";
      } else if (msg.includes("skipped") && !msg.startsWith("Imported 0")) {
        toastType = "success";
        title = "Import completed with duplicates";
      } else {
        toastType = "success";
        title = "Import successful";
      }

      toaster.create({ title, description: msg, type: toastType });

      await queryClient.invalidateQueries({
        queryKey: ["get", "/v1/projects/{projectID}/test-cases"],
      });

      e.target.value = "";
    } catch (err: any) {
      toaster.create({
        title: "Import failed",
        description: err?.message || "Failed to import test cases",
        type: "error",
      });
    }
  };

  const openBulkAssign = () => {
    setBulkAssignOpen(true);
    setBulkAssignStep("plan");
    setSelectedTestPlans([]);
    setBulkSelectedUsers([]);
  };

  const handleBulkUseInTestSession = async () => {
    // With "Select all" selectedRows is empty, the backend resolves the selection
    if (selectedCount === 0) return;
    const frozenRows = selectedRows.filter((row) => isFrozen(row.feature_or_module));
    if (frozenRows.length > 0) {
      toaster.error({
        title: t("test_cases.frozen_selection_title"),
        description: t("test_cases.frozen_selection_description", {
          codes: frozenRows.map((row) => row.code).join(", "),
        }),
        duration: 6000,
      });
      return;
    }

    // Drafts cannot be assigned to testers, so they are skipped once the user agrees.
    // The backend also finds the drafts on pages that are not loaded.
    let drafts: SelectionDrafts;
    try {
      drafts = await findSelectionDrafts(buildSelection());
    } catch (err: any) {
      toaster.error({
        title: t("test_cases.drafts_skipped.check_error"),
        description: err?.message,
      });
      return;
    }
    if ((drafts.count ?? 0) >= selectedCount) {
      toaster.error({
        title: t("test_cases.drafts_only.title"),
        description: t("test_cases.drafts_only.description"),
        duration: 6000,
      });
      return;
    }
    setSkippedDraftIds(drafts.test_case_ids ?? []);
    if ((drafts.count ?? 0) > 0) {
      setPendingDrafts(drafts);
      return;
    }
    openBulkAssign();
  };

  const handleTransferClick = (row: TestCase) => {
    setTestCaseToTransfer(row);
    setTargetProjectId("");
    setTargetFeatureOrModule("");
    setProjectSearchQuery("");
    setTransferModalOpen(true);
  };

  const handleBulkTransferClick = () => {
    if (selectedCount === 0) return;
    setTestCaseToTransfer(null);
    setTargetProjectId("");
    setTargetFeatureOrModule("");
    setProjectSearchQuery("");
    setTransferModalOpen(true);
  };

  const handleBulkDelete = async () => {
    if (selectedCount === 0) return;
    setBulkDeleting(true);
    try {
      const result = await bulkDeleteTestCases(buildSelection());
      toaster.success({
        title: t("test_cases.bulk_delete.success", { count: result?.deleted ?? 0 }),
      });
      await queryClient.invalidateQueries({
        queryKey: ["get", "/v1/projects/{projectID}/test-cases"],
      });
      clearSelection();
      setBulkDeleteOpen(false);
    } catch (err: any) {
      toaster.error({
        title: t("test_cases.delete.error"),
        description: err?.message,
      });
    } finally {
      setBulkDeleting(false);
    }
  };

  const handleExportClick = () => {
    if (selectedCount === 0) return;
    setExportFileName(`test-cases-${new Date().toISOString().slice(0, 10)}`);
    setExportFileFormat("XLSX");
    setExportModalOpen(true);
  };

  const handleExportConfirm = async () => {
    if (selectedCount === 0) return;
    try {
      setExporting(true);

      // The server loads the selected test cases, so "Select all" exports every page
      await exportTestCasesToFile({
        filename: exportFileName.trim(),
        fileformat: exportFileFormat,
        selection: buildSelection(),
      });

      toaster.success({
        title: "Export successful",
        description: `Exported ${selectedCount} test case(s) as ${exportFileFormat}.`,
      });
      setExportModalOpen(false);
    } catch (err: any) {
      toaster.error({
        title: "Export failed",
        description: err?.message || "Failed to export test cases",
      });
    } finally {
      setExporting(false);
    }
  };

  // Closed test plans are locked, so test cases can only be added to open ones
  const projectTestPlans = openTestPlans(
    Array.isArray(testPlansData)
      ? testPlansData
      : (testPlansData as any)?.test_plans ?? (testPlansData as any)?.data ?? [],
  );

  const filteredProjects = projectsList
    .filter((p: any) => String(p.id) !== String(projectId))
    .filter((proj: any) => {
      const query = projectSearchQuery.toLowerCase().trim();
      if (!query) return true;
      const name = (proj.name || proj.title || "").toLowerCase();
      const code = (proj.code || "").toLowerCase();
      return name.includes(query) || code.includes(query);
    });

  return (
    <div>
      <Toaster />
      <Heading as="h6" size="xl" color="fg.heading">
        {t("test_cases")}
      </Heading>
      <Text colorPalette={"gray.500"}>
        {t("test_cases.header_description")}
      </Text>
      <Flex
        py={"4"}
        px={"4"}
        align={"right"}
        mb={2}
        gap={3}
        alignItems={"flex-end"}
        className="actions"
      >
        {can("test_case.create") && (
          <>
            <Link
              to={"/projects/$projectId/test-cases/new"}
              params={{ projectId: projectId }}
            >
              <Button variant={"solid"} colorPalette="brand" size={"sm"}>
                {t("test_cases.add")}
              </Button>
            </Link>
            <Button colorPalette="success" size="sm" onClick={handleImportClick}>
              {t("test_cases.import_from_excel")}
            </Button>
          </>
        )}

        <input
          ref={fileInputRef}
          type="file"
          accept=".csv,.xlsx,.xls"
          style={{ display: "none" }}
          onChange={handleFileChange}
        />
      </Flex>

      <Tabs.Root defaultValue="all">
        <Tabs.List>
          <Tabs.Trigger value="all">
            <IconList />
            &nbsp;{t("test_cases.tab.all")}
          </Tabs.Trigger>

          <Tabs.Trigger color={"blue"} value="suggested">
            <IconListDetails />
            &nbsp;{t("test_cases.tab.suggested")}
          </Tabs.Trigger>
        </Tabs.List>
        <Tabs.Content value="all">
          <Box mt={2}>
            <SelectFeatureModule
              projectId={projectId}
              value={moduleFilter}
              onChange={setModuleFilter}
            />
          </Box>

          <Box mt={4}>
            <AppDataTable<TestCase, TestCaseListResponse>
              // @ts-expect-error TODO(sevenreup)
              query={queryFactory}
              columns={columns}
              defaultSort={{ key: "created_at", desc: true }}
              showGlobalFilter
              filterPlaceholder={t("test_cases.search_placeholder")}
              enableRowSelection={true}
              getRowId={getTestCaseRowId}
              allRowsSelection={allSelection}
              onAllRowsSelectionChange={setAllSelection}
              rowSelection={rowSelection}
              onRowSelectionChange={(newSelection) => {
                setRowSelection(newSelection);
              }}
              onRowSelectionChangeRows={(rows) => {
                setSelectedRows(rows);
              }}
              renderBulkActions={() => (
                <Menu.Root>
                  <Menu.Trigger asChild>
                    <Button size="sm" colorPalette="brand">
                      Manage selected
                    </Button>
                  </Menu.Trigger>
                  <Menu.Positioner>
                    <Menu.Content bg="bg.surface" border="1px solid" borderColor="border.subtle" shadow="md">
                      {can("test_plan.update") && (
                        <Menu.Item value="use-session" onClick={handleBulkUseInTestSession}>
                          {t("test_cases.use_in_test_session")}
                        </Menu.Item>
                      )}
                      <Menu.Item value="export" onClick={handleExportClick}>
                        Export
                      </Menu.Item>
                      {can("test_case.update") && (
                        <Menu.Item value="transfer" onClick={handleBulkTransferClick}>
                          {t("test_cases.transfer")}
                        </Menu.Item>
                      )}
                      {can("test_case.delete") && (
                        <Menu.Item value="delete" color="fg.error" onClick={() => setBulkDeleteOpen(true)}>
                          {t("test_cases.delete")}
                        </Menu.Item>
                      )}
                    </Menu.Content>
                  </Menu.Positioner>
                </Menu.Root>
              )}
              dataAccessor={(response) => {
                return (response?.test_cases ?? []) as TestCase[];
              }}
              paginationAccessor={(response) => {
                const pagination = response?.pagination;
                if (!pagination) return undefined;
                return {
                  total: pagination.total ?? 0,
                  page: pagination.page ?? 1,
                  pageSize: pagination.pageSize ?? 10,
                };
              }}
              rowActions={allowedRowActions([
                {
                  name: "view",
                  label: t("test_cases.view"),
                  icon: LuEye,
                  link: (row) =>
                    `/projects/${projectId}/test-cases/${String(row.id ?? "")}`,
                },
                {
                  name: "edit",
                  label: t("test_cases.edit"),
                  icon: LuPencil,
                  link: (row) =>
                    `/projects/${projectId}/test-cases/${String(row.id ?? "")}/edit`,
                },
                {
                  name: "branch",
                  label: t("test_cases.branch"),
                  icon: LuGitBranch,
                  onClick: async (row) => {
                    if (!row.id) return;
                    try {
                      const branched = await branchTestCase(String(row.id));
                      const newId = branched?.data?.id ?? (branched as any)?.id;

                      if (!newId) {
                        throw new Error(
                          "Branching did not return a new test case ID",
                        );
                      }

                      toaster.success({
                        title: t("test_cases.branch.success"),
                        description: t("test_cases.branch.success_description"),
                      });

                      await queryClient.invalidateQueries({
                        queryKey: ["get", "/v1/projects/{projectID}/test-cases"],
                      });

                      navigate({
                        to: "/projects/$projectId/test-cases/$testCaseId/edit",
                        params: { projectId, testCaseId: String(newId) },
                        search: { isBranched: true },
                      });
                    } catch (err: any) {
                      toaster.error({
                        title: t("test_cases.branch.error"),
                        description: err?.message || "Could not branch test case.",
                      });
                    }
                  },
                },
                {
                  name: "transfer",
                  label: t("test_cases.transfer"),
                  icon: LuArrowRightLeft,
                  onClick: (row) => handleTransferClick(row),
                },
                {
                  name: "toggle-draft",
                  label: (row) =>
                    row.is_draft
                      ? t("test_cases.unmark_as_draft")
                      : t("test_cases.mark_as_draft"),
                  onClick: async (row) => {
                    if (!row.id) return;
                    try {
                      if (row.is_draft) {
                        await unMarkTestCaseAsDraft(String(row.id));
                        toaster.success({ title: t("test_cases.unmark_draft.success") });
                      } else {
                        await markTestCaseAsDraft(String(row.id));
                        toaster.success({ title: t("test_cases.mark_draft.success") });
                      }
                      await queryClient.invalidateQueries({
                        queryKey: ["get", "/v1/projects/{projectID}/test-cases"],
                      });
                    } catch (err: any) {
                      toaster.error({
                        title: row.is_draft
                          ? t("test_cases.unmark_draft.error")
                          : t("test_cases.mark_draft.error"),
                        description: err?.message,
                      });
                    }
                  },
                },
                {
                  name: "use",
                  label: (row) =>
                    isFrozen(row.feature_or_module)
                      ? t("test_cases.use_in_test_session_frozen")
                      : row.is_draft
                        ? t("test_cases.use_in_test_session_draft")
                        : t("test_cases.use_in_test_session"),
                  disabled: (row) => isFrozen(row.feature_or_module) || Boolean(row.is_draft),
                  link: (row) =>
                    `/projects/${projectId}/test-cases/${String(row.id ?? "")}?tab=usage`,
                },
                {
                  name: "delete",
                  label: t("test_cases.delete"),
                  color: "fg.error",
                  onClick: async (row) => {
                    if (!row.id) return;
                    try {
                      await deleteTestCase(String(row.id));
                      toaster.success({ title: t("test_cases.delete.success") });
                      await queryClient.invalidateQueries({
                        queryKey: ["get", "/v1/projects/{projectID}/test-cases"],
                      });
                    } catch (err: any) {
                      toaster.error({
                        title: t("test_cases.delete.error"),
                        description: err?.message,
                      });
                    }
                  },
                },
              ])}
            />
          </Box>
        </Tabs.Content>
        <Tabs.Content value="completed">
          <ClosedTestCasesTab projectID={projectId} userMap={userMap} />
        </Tabs.Content>
        <Tabs.Content value="failing">
          <FailingTestCasesTab projectID={projectId} userMap={userMap} />
        </Tabs.Content>
        <Tabs.Content value="scheduled">
          <ScheduledTestCasesTab projectID={projectId} userMap={userMap} />
        </Tabs.Content>
        <Tabs.Content value="blocked">
          <BlockedTestCasesTab projectID={projectId} userMap={userMap} />
        </Tabs.Content>
        <Tabs.Content value="suggested">
          <SuggestedTestCasesTab projectID={projectId} />
        </Tabs.Content>
      </Tabs.Root>

      {/* Bulk delete confirmation */}
      <AppDialog
        open={bulkDeleteOpen}
        onOpenChange={(event) => !bulkDeleting && setBulkDeleteOpen(event.open)}
        title={t("test_cases.bulk_delete.title", { count: selectedCount })}
        footer={
          <>
            <Button
              variant="outline"
              onClick={() => setBulkDeleteOpen(false)}
              disabled={bulkDeleting}
            >
              {t("test_plans.cancel")}
            </Button>
            <Button colorPalette="red" onClick={handleBulkDelete} loading={bulkDeleting}>
              {t("test_cases.delete")}
            </Button>
          </>
        }
      >
        <Text color="fg.subtle">
          {t("test_cases.bulk_delete.description", { count: selectedCount })}
        </Text>
      </AppDialog>

      <DraftsSkippedDialog
        drafts={pendingDrafts}
        onCancel={() => {
          setPendingDrafts(null);
          setSkippedDraftIds([]);
        }}
        onConfirm={() => {
          setPendingDrafts(null);
          openBulkAssign();
        }}
      />

      {/* Bulk assign modal - Step 1: Select Test Plans with Checkboxes */}
      {bulkAssignStep === "plan" && (
        <AppDialog
          open={bulkAssignOpen}
          onOpenChange={(event) => {
            if (!event.open) {
              setBulkAssignOpen(false);
              setBulkAssignStep("plan");
              setSelectedTestPlans([]);
            }
          }}
          title={t("test_plans.bulk_assign_title")}
          footer={
            <>
              <Button variant="outline" onClick={() => setBulkAssignOpen(false)}>
                {t("test_plans.cancel")}
              </Button>
              <Button
                colorPalette="brand"
                disabled={selectedTestPlans.length === 0}
                onClick={() => {
                  setBulkAssignStep("users");
                }}
              >
                {t("test_plans.confirm_assignment")}
              </Button>
            </>
          }
        >
          <Box fontSize="sm" mb={3} color="fg.muted">
            Select test plan(s) to add {assignCount} test case(s)
          </Box>
          <Box maxH="300px" overflowY="auto" pr={2}>
            {projectTestPlans.length === 0 ? (
              <Text fontSize="sm" color="fg.muted" py={4} textAlign="center">
                No open test plans in this project. Closed test plans can't take new test cases.
              </Text>
            ) : (
              <CheckboxGroup
                value={selectedTestPlans}
                onValueChange={setSelectedTestPlans}
              >
                <Fieldset.Root>
                  <Fieldset.Content>
                    <For each={projectTestPlans}>
                      {(plan: any) => (
                        <Checkbox.Root
                          key={plan.id}
                          value={String(plan.id)}
                          p={3}
                          mb={2}
                          border="1px solid"
                          borderColor={
                            selectedTestPlans.includes(String(plan.id))
                              ? "border.positive"
                              : "border.subtle"
                          }
                          borderRadius="md"
                          bg={
                            selectedTestPlans.includes(String(plan.id))
                              ? "bg.muted"
                              : "transparent"
                          }
                          width="100%"
                        >
                          <Checkbox.HiddenInput />
                          <Checkbox.Control />
                          <Checkbox.Label width="100%">
                            <Text fontWeight="medium">
                              {plan.description || plan.name || `Test Plan #${plan.id}`}
                            </Text>
                            <Text fontSize="xs" color="fg.muted">
                              Kind: {plan.kind || "N/A"} · Status: {plan.status || "N/A"}
                            </Text>
                          </Checkbox.Label>
                        </Checkbox.Root>
                      )}
                    </For>
                  </Fieldset.Content>
                </Fieldset.Root>
              </CheckboxGroup>
            )}
          </Box>
        </AppDialog>
      )}

      {/* Bulk assign modal - Step 2: Select Users */}
      {bulkAssignStep === "users" && (
        <AppDialog
          open={bulkAssignOpen}
          onOpenChange={(event) => {
            if (!event.open) {
              setBulkAssignOpen(false);
              setBulkAssignStep("plan");
              setSelectedTestPlans([]);
            }
          }}
          title={t("test_plans.bulk_assign_title")}
          footer={
            <>
              <Button
                variant="outline"
                onClick={() => {
                  setBulkAssignStep("plan");
                }}
              >
                {t("test_plans.cancel")}
              </Button>
              <Button
                colorPalette="brand"
                disabled={bulkSelectedUsers.length === 0}
                onClick={async () => {
                  try {
                    await Promise.all(
                      selectedTestPlans.map((planId) =>
                        assignTestersToTestPlan(planId, {
                          project_id: Number(projectId),
                          test_plan_id: Number(planId),
                          ...(allSelection
                            ? {
                                all_test_cases: {
                                  user_ids: bulkSelectedUsers.map(Number),
                                  // Same filter the list was showing when "Select all" was used
                                  search: moduleFilter || allSelection.search,
                                  excluded_test_case_ids: allSelection.excludedIds,
                                },
                              }
                            : {
                                // Drafts the user agreed to skip; "Select all" skips them on the backend
                                planned_tests: selectedRows
                                  .filter((row) => !skippedDraftIds.includes(String(row.id)))
                                  .map((row) => ({
                                    test_case_id: String(row.id),
                                    user_ids: bulkSelectedUsers.map(Number),
                                  })),
                              }),
                        })
                      )
                    );

                    toaster.create({
                      title: "Success",
                      description: `Successfully assigned ${assignCount} test case(s) to test plan(s)`,
                      type: "success",
                    });

                    await queryClient.invalidateQueries({
                      queryKey: ["get", "/v1/test-plans/{testPlanID}/test-cases"],
                    });

                    setBulkSelectedUsers([]);
                    setBulkAssignOpen(false);
                    setBulkAssignStep("plan");
                    setSelectedTestPlans([]);
                    setSelectedRows([]);
                    setRowSelection({});
                    setAllSelection(null);
                    setSkippedDraftIds([]);
                  } catch (err: any) {
                    toaster.create({
                      title: "Assignment failed",
                      description: err?.message || "Failed to assign test cases to test plan",
                      type: "error",
                    });
                  }
                }}
              >
                {t("test_plans.confirm_assignment")}
              </Button>
            </>
          }
        >
          <Box fontSize="sm" mb={3} color="fg.muted">
            {t("test_plans.bulk_assign_description", {
              count: assignCount,
            })}
          </Box>
          {projectTesters.length === 0 ? (
            <Stack gap={2}>
              <Text color="fg.error">{t("testers.none_assigned")}</Text>
              <Button
                size="sm"
                colorPalette="brand"
                onClick={() =>
                  navigate({
                    to: "/projects/$projectId/testers/new",
                    params: { projectId },
                  })
                }
              >
                {t("testers.add_button")}
              </Button>
            </Stack>
          ) : (
            <CheckboxGroup value={bulkSelectedUsers} onValueChange={setBulkSelectedUsers}>
              <Fieldset.Root>
                <Fieldset.Legend fontSize="sm">
                  {t("test_plans.select_testers")}
                </Fieldset.Legend>
                <Fieldset.Content>
                  <For each={projectTesters}>
                    {(tester) => (
                      <Checkbox.Root key={tester.user_id} value={String(tester.user_id)}>
                        <Checkbox.HiddenInput />
                        <Checkbox.Control />
                        <Checkbox.Label>{tester.name}</Checkbox.Label>
                      </Checkbox.Root>
                    )}
                  </For>
                </Fieldset.Content>
              </Fieldset.Root>
            </CheckboxGroup>
          )}
        </AppDialog>
      )}

      {/* Export Test Cases Modal */}
      <AppDialog
        open={exportModalOpen}
        onOpenChange={(event) => {
          if (!event.open) {
            setExportModalOpen(false);
            setExportFileName("");
          }
        }}
        title={`Export ${selectedCount} Test Case(s)`}
        footer={
          <>
            <Button
              variant="outline"
              onClick={() => setExportModalOpen(false)}
            >
              {t("test_plans.cancel")}
            </Button>
            <Button
              colorPalette="brand"
              disabled={selectedCount === 0}
              loading={exporting}
              onClick={handleExportConfirm}
            >
              Export
            </Button>
          </>
        }
      >
        <Box fontSize="sm" mb={3} color="fg.muted">
          Choose a file name and format to export {selectedCount}{" "}
          selected test case(s).
        </Box>
        <Fieldset.Root>
          <Fieldset.Content>
            <Box mb={3}>
              <Text fontSize="xs" fontWeight="medium" mb={1}>
                File name
              </Text>
              <Input
                value={exportFileName}
                onChange={(e) => setExportFileName(e.target.value)}
                placeholder="e.g. login-tests"
              />
            </Box>
            <Box>
              <Text fontSize="xs" fontWeight="medium" mb={1}>
                File format
              </Text>
              <Select.Root
                collection={fileFormatCollection}
                value={[exportFileFormat]}
                onValueChange={(details) =>
                  setExportFileFormat(details.value[0] as ExportFileFormat)
                }
              >
                <Select.HiddenSelect />
                <Select.Control>
                  <Select.Trigger>
                    <Select.ValueText placeholder="Select format" />
                  </Select.Trigger>
                  <Select.IndicatorGroup>
                    <Select.Indicator />
                  </Select.IndicatorGroup>
                </Select.Control>
                <Select.Positioner>
                  <Select.Content>
                    {fileFormatCollection.items.map((item) => (
                      <Select.Item key={item.value} item={item}>
                        <Select.ItemText>{item.label}</Select.ItemText>
                        <Select.ItemIndicator />
                      </Select.Item>
                    ))}
                  </Select.Content>
                </Select.Positioner>
              </Select.Root>
            </Box>
          </Fieldset.Content>
        </Fieldset.Root>
      </AppDialog>

      {/* Transfer Test Case Modal */}
      <AppDialog
        open={transferModalOpen}
        onOpenChange={(event) => {
          if (!event.open) {
            setTransferModalOpen(false);
            setTestCaseToTransfer(null);
            setTargetProjectId("");
            setTargetFeatureOrModule("");
            setProjectSearchQuery("");
          }
        }}
        title={testCaseToTransfer ? t("test_cases.transfer") : `Transfer ${selectedCount} Test Case(s)`}
        footer={
          <>
            <Button variant="outline" onClick={() => setTransferModalOpen(false)}>
              {t("test_plans.cancel")}
            </Button>
            <Button
              colorPalette="brand"
              disabled={!targetProjectId || !targetFeatureOrModule.trim()}
              onClick={async () => {
                try {
                  const targetIdNum = Number(targetProjectId);
                  const featureOrModuleVal = targetFeatureOrModule.trim();

                  if (testCaseToTransfer?.id) {
                    await transferTestCase(String(testCaseToTransfer.id), {
                      target_project_id: targetIdNum,
                      feature_or_module: featureOrModuleVal,
                    });
                    toaster.success({
                      title: "Transfer successful",
                      description: "Test case moved to the target project successfully.",
                    });
                  } else {
                    const result = await bulkTransferTestCases({
                      selection: buildSelection(),
                      target_project_id: targetIdNum,
                      feature_or_module: featureOrModuleVal,
                    });
                    toaster.success({
                      title: t("test_cases.bulk_transfer.success", {
                        count: result?.transferred ?? 0,
                      }),
                    });
                  }

                  await queryClient.invalidateQueries({
                    queryKey: ["get", "/v1/projects/{projectID}/test-cases"],
                  });

                  setTransferModalOpen(false);
                  setTestCaseToTransfer(null);
                  setTargetProjectId("");
                  setTargetFeatureOrModule("");
                  setProjectSearchQuery("");
                  clearSelection();
                } catch (err: any) {
                  toaster.error({
                    title: "Transfer failed",
                    description: err?.message || "Failed to transfer test case(s)",
                  });
                }
              }}
            >
              Confirm Transfer
            </Button>
          </>
        }
      >
        <Box fontSize="sm" mb={3} color="fg.muted">
          {testCaseToTransfer
            ? `Select the destination project and feature/module to move test case "${testCaseToTransfer.title}" (${testCaseToTransfer.code}):`
            : `Select the destination project and feature/module to move ${selectedCount} selected test case(s):`}
        </Box>
        
        <Fieldset.Root>
          <Fieldset.Content>
            <Box mb={3} position="relative">
              <Text fontSize="xs" fontWeight="medium" mb={1}>Target Project</Text>
              
              <input
                type="text"
                placeholder="Search or select a project..."
                value={projectSearchQuery}
                onFocus={() => {
                  if (!projectSearchQuery && !targetProjectId) {
                    setProjectSearchQuery(" ");
                  }
                }}
                onChange={(e) => {
                  setProjectSearchQuery(e.target.value);
                  if (targetProjectId) {
                    setTargetProjectId("");
                    setTargetFeatureOrModule("");
                  }
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    if (filteredProjects.length === 1) {
                      const proj = filteredProjects[0];
                      setTargetProjectId(String(proj.id));
                      setProjectSearchQuery(proj.name || proj.title || "");
                      setTargetFeatureOrModule("");
                    }
                  }
                }}
                style={{
                  width: "100%",
                  padding: "8px",
                  borderRadius: "6px",
                  border: "1px solid var(--chakra-colors-border-subtle)",
                  background: "var(--chakra-colors-bg-surface)",
                }}
              />

              {projectSearchQuery !== "" && !targetProjectId && (
                <Box
                  position="absolute"
                  top="100%"
                  left="0"
                  right="0"
                  mt={1}
                  maxH="200px"
                  overflowY="auto"
                  bg="bg.surface"
                  border="1px solid"
                  borderColor="border.subtle"
                  borderRadius="md"
                  boxShadow="md"
                  zIndex={10}
                >
                  {filteredProjects.length === 0 ? (
                    <Box p={2} fontSize="sm" color="fg.muted" textAlign="center">
                      No matching projects found
                    </Box>
                  ) : (
                    filteredProjects.map((proj: any) => (
                      <Box
                        key={proj.id}
                        px={3}
                        py={2}
                        fontSize="sm"
                        cursor="pointer"
                        _hover={{ bg: "bg.muted" }}
                        onClick={() => {
                          setTargetProjectId(String(proj.id));
                          setProjectSearchQuery(proj.name || proj.title || "");
                          setTargetFeatureOrModule("");
                        }}
                      >
                        <Text fontWeight="medium">{proj.name || proj.title}</Text>
                        {proj.code && (
                          <Text fontSize="xs" color="fg.muted">Code: {proj.code}</Text>
                        )}
                      </Box>
                    ))
                  )}
                </Box>
              )}
            </Box>

            <Box>
              <Text fontSize="xs" fontWeight="medium" mb={1}>Target Feature or Module</Text>
              <SelectFeatureModule
                key={targetProjectId}
                projectId={targetProjectId}
                value={targetFeatureOrModule}
                onChange={setTargetFeatureOrModule}
              />
            </Box>
          </Fieldset.Content>
        </Fieldset.Root>
      </AppDialog>
    </div>
  );
}

function ClosedTestCasesTab({
  projectID,
  userMap,
}: {
  projectID: string;
  userMap: Record<number, string>;
}) {
  const { data, isLoading, error } = useClosedTestCasesQuery(projectID);
  const { t } = useTranslation();
  return (
    <TestCasesTable
      testCases={data?.test_cases ?? []}
      isLoading={isLoading}
      error={error}
      loadingMessage={t("test_cases.loading.closed")}
      errorMessage={t("test_cases.error.closed")}
      userMap={userMap}
    />
  );
}

function FailingTestCasesTab({
  projectID,
  userMap,
}: {
  projectID: string;
  userMap: Record<number, string>;
}) {
  const { data, isLoading, error } = useFailingTestCasesQuery(projectID);
  const { t } = useTranslation();
  return (
    <TestCasesTable
      testCases={data?.test_cases ?? []}
      isLoading={isLoading}
      error={error}
      loadingMessage={t("test_cases.loading.failing")}
      errorMessage={t("test_cases.error.failing")}
      userMap={userMap}
    />
  );
}

function ScheduledTestCasesTab({
  projectID,
  userMap,
}: {
  projectID: string;
  userMap: Record<number, string>;
}) {
  const { data, isLoading, error } = useScheduledTestCasesQuery(projectID);
  const { t } = useTranslation();
  return (
    <TestCasesTable
      testCases={data?.test_cases ?? []}
      isLoading={isLoading}
      error={error}
      loadingMessage={t("test_cases.loading.scheduled")}
      errorMessage={t("test_cases.error.scheduled")}
      userMap={userMap}
    />
  );
}

function BlockedTestCasesTab({
  projectID,
  userMap,
}: {
  projectID: string;
  userMap: Record<number, string>;
}) {
  const { data, isLoading, error } = useBlockedTestCasesQuery(projectID);
  const { t } = useTranslation();
  return (
    <TestCasesTable
      testCases={data?.test_cases ?? []}
      isLoading={isLoading}
      error={error}
      loadingMessage={t("test_cases.loading.blocked")}
      errorMessage={t("test_cases.error.blocked")}
      userMap={userMap}
    />
  );
}

type TestCasesTableProps = {
  testCases: any[];
  isLoading: boolean;
  error: any;
  loadingMessage: string;
  errorMessage: string;
  userMap: Record<number, string>;
};

function TestCasesTable({
  testCases,
  isLoading,
  error,
  loadingMessage,
  errorMessage,
  userMap,
}: TestCasesTableProps) {
  const { t } = useTranslation();
  if (isLoading) return <p>{loadingMessage}</p>;
  if (error) return <p>{errorMessage}</p>;

  return (
    <Table.Root>
      <Table.Header>
        <Table.Row>
          <Table.ColumnHeader>{t("test_cases.column.code")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.title")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.status")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.result")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.executed_by")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.notes")}</Table.ColumnHeader>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {testCases.map((tc: any) => (
          <Table.Row key={tc.id}>
            <Table.Cell>{tc.code}</Table.Cell>
            <Table.Cell>{tc.title}</Table.Cell>
            <Table.Cell>{tc.status}</Table.Cell>
            <Table.Cell>{tc.result}</Table.Cell>
            <Table.Cell>{userMap[tc.executed_by] ?? tc.executed_by}</Table.Cell>
            <Table.Cell>{tc.notes}</Table.Cell>
          </Table.Row>
        ))}
      </Table.Body>
    </Table.Root>
  );
}

function SuggestedTestCasesTab({ projectID }: { projectID: string }) {
  const { t } = useTranslation();
  // Reviewing suggestions takes the editor role
  const canEdit = useProjectAccess(projectID).can("test_case.update");
  const queryClient = useQueryClient();
  const { data, isLoading, error } = useSuggestedTestCasesQuery(projectID);

  const handleApprove = async (id: string) => {
    try {
      await approveSuggestedTestCase(id);
      toaster.success({ title: t("test_cases.approve.success") });
      queryClient.invalidateQueries({
        queryKey: ["get", "/v1/projects/{projectID}/test-cases/suggested"],
      });
      queryClient.invalidateQueries({
        queryKey: ["get", "/v1/projects/{projectID}/test-cases"],
      });
    } catch (err: any) {
      toaster.error({
        title: t("test_cases.approve.error"),
        description: err?.message,
      });
    }
  };

  const handleReject = async (id: string) => {
    try {
      await rejectSuggestedTestCase(id);
      toaster.success({ title: t("test_cases.reject.success") });
      queryClient.invalidateQueries({
        queryKey: ["get", "/v1/projects/{projectID}/test-cases/suggested"],
      });
    } catch (err: any) {
      toaster.error({
        title: t("test_cases.reject.error"),
        description: err?.message,
      });
    }
  };

  if (isLoading) return <p>{t("test_cases.loading.suggested")}</p>;
  if (error) return <p>{t("test_cases.error.suggested")}</p>;

  return (
    <Table.Root>
      <Table.Header>
        <Table.Row>
          <Table.ColumnHeader>{t("test_cases.column.code")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.title")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.description")}</Table.ColumnHeader>
          <Table.ColumnHeader>{t("test_cases.column.actions")}</Table.ColumnHeader>
        </Table.Row>
      </Table.Header>
      <Table.Body>
        {(data?.test_cases ?? []).map((tc: any) => (
          <Table.Row key={tc.id}>
            <Table.Cell>{tc.code}</Table.Cell>
            <Table.Cell>{tc.title}</Table.Cell>
            <Table.Cell>{tc.description}</Table.Cell>
            <Table.Cell>
              <Flex gap="2" display={canEdit ? "flex" : "none"}>
                <Button
                  size="sm"
                  colorPalette="green"
                  onClick={() => handleApprove(String(tc.id))}
                >
                  {t("test_cases.approve")}
                </Button>
                <Button
                  size="sm"
                  colorPalette="red"
                  onClick={() => handleReject(String(tc.id))}
                >
                  {t("test_cases.reject")}
                </Button>
              </Flex>
            </Table.Cell>
          </Table.Row>
        ))}
      </Table.Body>
    </Table.Root>
  );
}