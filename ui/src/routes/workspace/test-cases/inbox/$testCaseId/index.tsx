import { useEffect, useState, useRef } from "react";
import {
  Box,
  Button,
  Badge,
  Container,
  Heading,
  Input,
  Link as ChakraLink,
  Menu,
  Flex,
  Portal,
  Text,
  Textarea,
  NativeSelect,
} from "@chakra-ui/react";
import {
  IconChevronDown,
  IconChevronLeft,
  IconChevronRight,
} from "@tabler/icons-react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import {
  findInboxFilterOptionsQueryOptions,
  findInboxNavigationQueryOptions,
  findTestCaseInboxByIdQueryOptions,
  findTestCaseSummaryQueryOptions,
  hasActiveInboxFilters,
} from "@/data/queries/test-cases";
import { useInboxFilters } from "@/lib/inbox-filters-context";
import {
  useQuery,
  useSuspenseQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import {
  markInboxTestCaseViewed,
  markInboxTestCaseUnread,
} from "@/services/TestCaseService";
import {
  createTestRun,
  executeTestRun,
  uploadTestRunAttachment,
} from "@/services/TestRunService";
import { toaster } from "@/components/ui/toaster";
import $api from "@/lib/api/query";
import { components } from "@/lib/api/v1";
import { MarkdownChecklist } from "@/components/MarkdownChecklist";
import { invalidateTestPlanProgress } from "@/services/TestPlanService";
import {
  applyChecklistState,
  useChecklistState,
} from "@/lib/markdown-checklist";
import {
  descriptionChecklistKey,
  preconditionsChecklistKey,
} from "@/lib/preconditions-checklist";
import { useAuth } from "@/hooks/isLoggedIn";
import { AppDialog } from "@/components/ui/app-dialog";
import { useExecuteTestCaseMutation } from "@/services/TestExecutionService";

// An inbox row is a test case in a test plan, so links carry the plan. Without it the
// server opens the open assignment of the test case.
type InboxItemSearch = {
  plan?: number;
};

export const Route = createFileRoute(
  "/workspace/test-cases/inbox/$testCaseId/",
)({
  validateSearch: (search): InboxItemSearch => {
    const plan = Number((search as any)?.plan);
    return {
      plan: Number.isInteger(plan) && plan > 0 ? plan : undefined,
    };
  },
  loaderDeps: ({ search: { plan } }) => ({ plan }),
  loader: ({ context: { queryClient }, params: { testCaseId }, deps: { plan } }) =>
    queryClient.ensureQueryData(findTestCaseInboxByIdQueryOptions(testCaseId, plan)),
  component: TestCaseInboxItem,
});

function TestCaseInboxItem() {
  const { testCaseId } = Route.useParams();
  const { plan } = Route.useSearch();
  // Keyed so typed results and attachments don't carry over between inbox rows
  return <InboxTestCaseView key={`${testCaseId}:${plan ?? ""}`} />;
}

type InboxNavigationData =
  components["schemas"]["schema.InboxNavigationResponse"];

// Quick responses for the result box. "Works as expected" records a pass straight away,
// the others only prefill the text so the tester adds the details.
const QUICK_RESPONSES = [
  { label: "Works as expected", autoSubmit: true },
  { label: "Works partially", autoSubmit: false },
  { label: "Unable to test", autoSubmit: false },
] as const;

type AgentOption = {
  id: string;
  label: string;
  capability: string;
};

// Keep agent choices extensible. IDs can later map to registered agent IDs returned
// by the agent registration API instead of assuming a fixed runner enum.
const AGENT_OPTIONS: AgentOption[] = [
  { id: "browseruse", label: "Browser Use", capability: "Browser / web testing" },
  { id: "playwright", label: "Playwright", capability: "Browser / web testing" },
  { id: "cypress", label: "Cypress", capability: "Browser / web testing" },
  { id: "basi", label: "Basi", capability: "Script-based testing" },
  { id: "mcp", label: "MCP agent", capability: "Tools / browser / MCP" },
  { id: "claude-code", label: "Claude Code", capability: "Agentic testing / repository tools" },
  { id: "codex", label: "OpenAI Codex", capability: "Agentic testing / repository tools" },
  { id: "openhands", label: "OpenHands", capability: "Browser / desktop / repository tools" },
  { id: "android-testing", label: "Android testing agent", capability: "Android testing" },
  { id: "ios-testing", label: "iOS testing agent", capability: "iOS testing" },
  { id: "desktop-windows", label: "Windows desktop agent", capability: "Desktop Windows" },
  { id: "desktop-macos", label: "macOS desktop agent", capability: "Desktop macOS" },
  { id: "desktop-linux", label: "Linux desktop agent", capability: "Desktop Linux" },
  { id: "custom", label: "Registered custom agent", capability: "Custom registered capabilities" },
];

type ActionItem = {
  value: string;
  label: string;
  onSelect: () => void;
  disabled?: boolean;
};

// Chakra v3 menus need the Portal + Positioner wrapper, otherwise the popup isn't
// positioned against the trigger and can be clipped or hidden behind other content.
function ActionsMenu({ items }: { items: ActionItem[] }) {
  return (
    <Menu.Root positioning={{ placement: "bottom-end" }}>
      <Menu.Trigger asChild>
        <Button size="sm" variant="outline" colorPalette="brand">
          <IconChevronDown />
          Actions
        </Button>
      </Menu.Trigger>
      <Portal>
        <Menu.Positioner>
          <Menu.Content
            bg="bg.surface"
            border="sm"
            borderColor="border.subtle"
            zIndex="dropdown"
          >
            {items.map((item) => (
              <Menu.Item
                key={item.value}
                value={item.value}
                disabled={item.disabled}
                onClick={item.onSelect}
              >
                {item.label}
              </Menu.Item>
            ))}
          </Menu.Content>
        </Menu.Positioner>
      </Portal>
    </Menu.Root>
  );
}

// Steps through the inbox in list order (newest first), one test case at a time
function InboxNavigation({
  nav,
  isPending,
  onGoTo,
}: {
  nav?: InboxNavigationData;
  isPending: boolean;
  onGoTo: (id: string, testPlanID?: number) => void;
}) {
  return (
    <Flex justify="space-between" align="center" mb={4} gap={2}>
      <Button
        size="sm"
        variant="outline"
        colorPalette="brand"
        disabled={isPending || !nav?.previous_id}
        onClick={() => nav?.previous_id && onGoTo(nav.previous_id, nav.previous_test_plan_id)}
        title="Previous test case in the list"
      >
        <IconChevronLeft />
        Previous
      </Button>
      {nav?.position && nav?.total ? (
        <Text fontSize="sm" color="fg.muted">
          {nav.position} of {nav.total}
        </Text>
      ) : null}
      <Button
        size="sm"
        variant="outline"
        colorPalette="brand"
        disabled={isPending || !nav?.next_id}
        onClick={() => nav?.next_id && onGoTo(nav.next_id, nav.next_test_plan_id)}
        title="Next test case in the list"
      >
        Next
        <IconChevronRight />
      </Button>
    </Flex>
  );
}

function InboxTestCaseView() {
  const { testCaseId } = Route.useParams();
  const { plan } = Route.useSearch();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const auth = useAuth();
  const currentUser = auth.user;

  const { data: testCase } = useSuspenseQuery(
    findTestCaseInboxByIdQueryOptions(testCaseId, plan),
  );

  const tc = testCase;
  const isDraft = tc.is_draft;
  const testPlanID = tc.test_plan_id ?? 0;

  // Previous/Next follow the list as filtered in the inbox toolbar
  const inboxFilters = useInboxFilters();
  const isFiltered = hasActiveInboxFilters(inboxFilters);
  const { data: nav, isPending: isPendingNav } = useQuery(
    findInboxNavigationQueryOptions(testCaseId, testPlanID, inboxFilters),
  );
  const goToTestCase = (id: string, nextPlanID?: number) =>
    navigate({
      to: "/workspace/test-cases/inbox/$testCaseId",
      params: { testCaseId: id },
      search: { plan: nextPlanID || undefined },
    });
  const navigation = (
    <InboxNavigation
      nav={nav}
      isPending={isPendingNav}
      onGoTo={goToTestCase}
    />
  );

  const [resultText, setResultText] = useState("");
  const [attachmentFiles, setAttachmentFiles] = useState<File[]>([]);
  const attachmentInputRef = useRef<HTMLInputElement | null>(null);
  const resultInputRef = useRef<HTMLTextAreaElement | null>(null);

  const checklist = useChecklistState(
    descriptionChecklistKey(currentUser?.user_id, testCaseId),
    tc.description ?? "",
  );
  const preconditionsChecklist = useChecklistState(
    preconditionsChecklistKey(currentUser?.user_id, testCaseId),
    tc.preconditions ?? "",
  );

  // Reuse already-cached inbox filter options (which include project labels) before fetching
  const { data: filterOptions } = useQuery(
    findInboxFilterOptionsQueryOptions(inboxFilters.includeClosed, inboxFilters.projectId),
  );
  const cachedProjectTitle =
    (tc as { project_title?: string }).project_title ??
    filterOptions?.projects?.find((p) => Number(p.value) === tc.project_id)?.label;

  const { data: project } = $api.useQuery(
    "get",
    "/v1/projects/{projectID}",
    { params: { path: { projectID: tc.project_id!.toString() } } },
    { enabled: Boolean(tc.project_id) && !cachedProjectTitle },
  );

  const projectTitle =
    cachedProjectTitle ??
    (project as { title?: string; name?: string } | undefined)?.title ??
    (project as { title?: string; name?: string } | undefined)?.name ??
    (tc.project_id ? `Project #${tc.project_id}` : undefined);

  const { data: { environments = [] } = {} } = $api.useQuery(
    "get",
    "/v1/projects/{projectID}/environments",
    { params: { path: { projectID: tc.project_id!.toString() } } },
    { enabled: Boolean(tc.project_id) },
  );

  const env = environments.find((e: any) => e.id === tc.environment_id);
  const [agentRunOpen, setAgentRunOpen] = useState(false);
  const [selectedEnvironmentId, setSelectedEnvironmentId] = useState(
    tc.environment_id ? String(tc.environment_id) : "",
  );
  const [selectedAgent, setSelectedAgent] = useState(
    AGENT_OPTIONS.some((agent) => agent.id === (tc as { runner?: string }).runner)
      ? (tc as { runner: string }).runner
      : "browseruse",
  );
  const [customAgentId, setCustomAgentId] = useState("");
  const [agentApiKey, setAgentApiKey] = useState("");
  const executeAgentMutation = useExecuteTestCaseMutation();

  const markViewedMutation = useMutation({
    mutationFn: () => markInboxTestCaseViewed(testCaseId, testPlanID),
    onSuccess: () => {
      // Refreshes the inbox list, this item and the unseen count
      queryClient.invalidateQueries({ queryKey: ["testCases", "inbox"] });
    },
  });

  const markUnreadMutation = useMutation({
    mutationFn: () => markInboxTestCaseUnread(testCaseId, testPlanID),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["testCases", "inbox"] });
      navigate({ to: "/workspace/test-cases/inbox" });
    },
    onError: () => {
      toaster.create({
        title: "Error",
        description: "Failed to mark test case as unread",
        type: "error",
      });
    },
  });

  useEffect(() => {
    if (!tc.is_viewed) {
      markViewedMutation.mutate();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [testCaseId, tc.is_viewed]);

  const executeMutation = useMutation({
    // `result` lets a quick response pill submit without waiting for state to update
    mutationFn: async ({
      status,
      result,
    }: {
      status: "passed" | "failed";
      result?: string;
    }) => {
      const actualResult = (result ?? resultText).trim();
      if (!actualResult) throw new Error("Observed behaviour (result) is required.");
      if (!tc.id) throw new Error("Test case ID is missing.");
      if (!currentUser?.user_id) throw new Error("User ID is missing.");
      if (!tc.project_id || !tc.test_plan_id) {
        throw new Error("Project ID or Test Plan ID is missing.");
      }

      // Step 1: create a new manual run
      const run = await createTestRun({
        test_case_id: tc.id,
        test_plan_id: tc.test_plan_id,
        project_id: tc.project_id,
        owner_id: currentUser.user_id,
        tested_by_id: currentUser.user_id,
        assigned_to_id: currentUser.user_id,
      });

      if (!run?.id) throw new Error("Run ID is missing.");

      // Step 2: record the result immediately
      const response = await executeTestRun(run.id, {
        test_run_id: run.id,
        result_state: status,
        actual_result: actualResult,
        // snapshot of the description with the steps the tester ticked
        expected_result: tc.description
          ? applyChecklistState(tc.description, checklist.checked)
          : tc.description,
        environment_id: tc.environment_id,
        tested_on: new Date().toISOString(),
        is_closed: false,
      });

      const resultId = response.data?.result_id;

      if (attachmentFiles.length > 0) {
        if (!resultId) {
          throw new Error("Attachment upload failed because execution response did not return a result_id.");
        }
        for (const file of attachmentFiles) {
          await uploadTestRunAttachment(resultId, file);
        }
      }
    },
    onSuccess: () => {
      // Move on to the next test case so testers can keep going without the list
      const nextId = nav?.next_id;
      toaster.create({
        title: "Success",
        description: nextId
          ? "Test result recorded. Moved to the next test case."
          : isFiltered
            ? "Test result recorded. That was the last test case matching your filters."
            : "Test result recorded. That was the last test case in your inbox.",
        type: "success",
      });
      setResultText("");
      checklist.reset();
      setAttachmentFiles([]);
      if (attachmentInputRef.current) {
        attachmentInputRef.current.value = "";
      }

      // Refreshes the inbox list (whatever filters are applied), this item, the counts
      // and the filter options
      queryClient.invalidateQueries({ queryKey: ["testCases", "inbox"] });
      queryClient.invalidateQueries(findTestCaseSummaryQueryOptions());
      if (tc.test_plan_id) {
        invalidateTestPlanProgress(queryClient, tc.test_plan_id);
      }

      if (nextId) {
        goToTestCase(nextId, nav?.next_test_plan_id);
      }
    },
    onError: () => {
      toaster.create({
        title: "Error",
        description: "Failed to record test result",
        type: "error",
      });
    },
  });

  // Quick response pills: "Works as expected" records a pass right away, the others
  // prefill the result box and focus it so the tester can add details.
  const handleQuickResponse = (
    label: (typeof QUICK_RESPONSES)[number]["label"],
    autoSubmit: boolean,
  ) => {
    const typed = resultText.trim();
    const isPillText = QUICK_RESPONSES.some(
      (q) => typed === q.label || typed === `${q.label}:`,
    );

    if (autoSubmit) {
      // Keep anything the tester already typed instead of dropping it
      const result = typed && !isPillText ? `${label}: ${typed}` : label;
      executeMutation.mutate({ status: "passed", result });
      return;
    }

    const next = typed && !isPillText ? `${label}: ${typed}` : `${label}: `;
    setResultText(next);
    // Wait for the textarea to update, then put the cursor at the end
    requestAnimationFrame(() => {
      const el = resultInputRef.current;
      if (!el) return;
      el.focus();
      el.setSelectionRange(next.length, next.length);
    });
  };

  const handleRunWithAgent = async () => {
    if (!tc.id) {
      toaster.create({ title: "Error", description: "Test case ID is missing.", type: "error" });
      return;
    }
    if (!selectedAgent) {
      toaster.create({ title: "Error", description: "Select an agent before starting.", type: "error" });
      return;
    }
    const agentId = selectedAgent === "custom"
      ? customAgentId.trim()
      : selectedAgent;
    if (!agentId) {
      toaster.create({
        title: "Error",
        description: "Enter the registered agent ID.",
        type: "error",
      });
      return;
    }

    try {
      await executeAgentMutation.mutateAsync({
        testCaseID: tc.id,
        testPlanID: tc.test_plan_id,
        runner: agentId,
      });
      setAgentApiKey("");
      setAgentRunOpen(false);
      toaster.create({
        title: "Agent run started",
        description: `Started ${selectedAgent} execution.`,
        type: "success",
      });
    } catch (error) {
      toaster.create({
        title: "Could not start agent run",
        description: error instanceof Error ? error.message : "Unknown error occurred",
        type: "error",
      });
    }
  };

  const goToTestPlan = () =>
    navigate({ to: `/projects/${tc.project_id}/test-plans/${tc.test_plan_id}/` });

  // A closed test plan is locked, so its test cases open read only
  if (tc.is_test_plan_closed || tc.is_closed) {
    return (
      <Box>
        {navigation}
        <Flex alignItems="center" justifyContent="space-between" gap={2}>
          <Heading size="lg" color="fg.heading">
            {tc.title}
          </Heading>
          <ActionsMenu
            items={[
              { value: "test-plan", label: "Go to Test Plan", onSelect: goToTestPlan },
            ]}
          />
        </Flex>
        <Badge colorScheme="gray" ml={2}>
          {tc.is_test_plan_closed ? "Test plan closed" : "Closed"}
        </Badge>
        {tc.project_id && projectTitle && (
          <Text mt={2} color="fg.muted">
            <strong>Project:</strong>{" "}
            <ChakraLink
              asChild
              color="inherit"
              textDecoration="none"
              _hover={{ color: "brand.fg", textDecoration: "underline" }}
            >
              <Link
                to="/projects/$projectId"
                params={{ projectId: String(tc.project_id) }}
              >
                {projectTitle}
              </Link>
            </ChakraLink>
          </Text>
        )}
        {tc.test_plan_name && (
          <Text mt={2} color="fg.muted">
            <strong>Test plan:</strong> {tc.test_plan_name}
          </Text>
        )}
        {tc.preconditions && (
          <Box mt={2}>
            <Heading size="sm" mb={2} color="fg.heading">
              Preconditions
            </Heading>
            <MarkdownChecklist markdown={tc.preconditions} />
          </Box>
        )}
        {tc.description && (
          <Box mt={2}>
            <MarkdownChecklist markdown={tc.description} />
          </Box>
        )}
        <Text mt={4} color="fg.subtle">
          {tc.is_test_plan_closed
            ? "This test plan is closed. Results can no longer be recorded."
            : "This test case is closed. Results can no longer be recorded."}
        </Text>
      </Box>
    );
  }

  return (
    <Box>
      {navigation}
      <Flex alignItems="center" justifyContent="space-between">
        <Heading size="lg" color="fg.heading">
          {tc.title}
        </Heading>
        <Menu.Root>
          <Menu.Trigger asChild>
            <Button size="sm" variant="outline" colorPalette="brand">
              <IconChevronDown />
              Actions
            </Button>
          </Menu.Trigger>
          <Menu.Content bg="bg.surface" border="sm" borderColor="border.subtle">
            <Menu.Item
              value="test-plan"
              onClick={() => navigate({ to: `/projects/${tc.project_id}/test-plans/${tc.test_plan_id}/` })}
            >
              Go to Test Plan
            </Menu.Item>
            <Menu.Item value="" onClick={() => navigate({ to: `/projects/${tc.project_id}/test-cases/${testCaseId}/` })}>
              View
            </Menu.Item>
            <Menu.Item value="run-with-agent" onClick={() => setAgentRunOpen(true)}>
              Run with agent
            </Menu.Item>
            {tc.is_viewed && (
              <>
                <Menu.Separator />
                <Menu.Item
                  value="mark-unread"
                  disabled={markUnreadMutation.isPending}
                  onClick={() => markUnreadMutation.mutate()}
                >
                  Mark as Unread
                </Menu.Item>
              </>
            )}
          </Menu.Content>
        </Menu.Root>
      </Flex>

      <AppDialog
        title="Run test with agent"
        open={agentRunOpen}
        onOpenChange={({ open }) => setAgentRunOpen(open)}
        showCloseTrigger
        footer={
          <Flex justify="flex-end" gap={2}>
            <Button variant="outline" onClick={() => setAgentRunOpen(false)}>
              Cancel
            </Button>
            <Button
              colorPalette="brand"
              loading={executeAgentMutation.isPending}
              onClick={handleRunWithAgent}
            >
              Start
            </Button>
          </Flex>
        }
      >
        <Flex direction="column" gap={4}>
          <Box>
            <Text mb={2} fontWeight="medium">Environment</Text>
            <NativeSelect.Root>
              <NativeSelect.Field
                value={selectedEnvironmentId}
                onChange={(event) => setSelectedEnvironmentId(event.target.value)}
                aria-label="Environment"
              >
                <option value="">Default environment</option>
                {environments.map((environment: any) => (
                  <option key={environment.id} value={String(environment.id)}>
                    {environment.name || environment.title || `Environment ${environment.id}`}
                  </option>
                ))}
              </NativeSelect.Field>
              <NativeSelect.Indicator />
            </NativeSelect.Root>
          </Box>

          <Box>
            <Text mb={2} fontWeight="medium">Agent</Text>
            <NativeSelect.Root>
              <NativeSelect.Field
                value={selectedAgent}
                onChange={(event) => setSelectedAgent(event.target.value)}
                aria-label="Agent"
              >
                {AGENT_OPTIONS.map((agent) => (
                  <option key={agent.id} value={agent.id}>
                    {agent.label} - {agent.capability}
                  </option>
                ))}
              </NativeSelect.Field>
              <NativeSelect.Indicator />
            </NativeSelect.Root>
            {selectedAgent !== "custom" && (
              <Text mt={2} fontSize="xs" color="fg.muted">
                {AGENT_OPTIONS.find((agent) => agent.id === selectedAgent)?.capability}
              </Text>
            )}
          </Box>

          {selectedAgent === "custom" && (
            <Box>
              <Text mb={2} fontWeight="medium">Registered agent ID</Text>
              <Input
                value={customAgentId}
                onChange={(event) => setCustomAgentId(event.target.value)}
                placeholder="Enter an agent registration ID"
                autoComplete="off"
              />
              <Text mt={2} fontSize="xs" color="fg.muted">
                Supports agents registered with MCP or one of the test execution capabilities.
              </Text>
            </Box>
          )}

          <Box>
            <Text mb={2} fontWeight="medium">API key <Text as="span" color="fg.muted" fontWeight="normal">(optional)</Text></Text>
            <Input
              type="password"
              value={agentApiKey}
              onChange={(event) => setAgentApiKey(event.target.value)}
              placeholder="Enter model API key"
              autoComplete="off"
            />
          </Box>
        </Flex>
      </AppDialog>

      <Container my="4">
        <Text color="fg.muted">
          <strong>Code:</strong> {tc.code}
        </Text>
        {tc.project_id && projectTitle && (
          <Text color="fg.muted">
            <strong>Project:</strong>{" "}
            <ChakraLink
              asChild
              color="inherit"
              textDecoration="none"
              _hover={{ color: "brand.fg", textDecoration: "underline" }}
            >
              <Link
                to="/projects/$projectId"
                params={{ projectId: String(tc.project_id) }}
              >
                {projectTitle}
              </Link>
            </ChakraLink>
          </Text>
        )}
        {tc.test_plan_name && (
          <Text color="fg.muted">
            <strong>Test plan:</strong> {tc.test_plan_name}
          </Text>
        )}
        {tc.preconditions && (
          <Box mt={2}>
            <Heading size="sm" mb={2} color="fg.heading">
              Preconditions
            </Heading>
            {/* Ticks are kept in the browser only, separate from the description steps */}
            <MarkdownChecklist
              markdown={tc.preconditions}
              checked={preconditionsChecklist.checked}
              onToggle={isDraft ? undefined : preconditionsChecklist.toggle}
              onReset={preconditionsChecklist.reset}
              itemLabel="preconditions"
            />
          </Box>
        )}
        <Box mt={2}>
          <Heading size="sm" mb={2} color="fg.heading">
            Description
          </Heading>
          {tc.description ? (
            <MarkdownChecklist
              markdown={tc.description}
              checked={checklist.checked}
              onToggle={isDraft ? undefined : checklist.toggle}
              onReset={checklist.reset}
            />
          ) : (
            <Text color="fg.subtle">No description provided.</Text>
          )}
        </Box>
        <Text color="fg.muted">
          <strong>Kind:</strong> {tc.kind}
        </Text>
        <Text>
          <strong>Environment:</strong> {env ? env.name : "Not specified"}
        </Text>
        {isDraft && (
          <Badge colorPalette="warning" variant="subtle">
            Draft
          </Badge>
        )}
      </Container>

      <Container p="4" border="sm" borderColor="border.subtle" bg="bg.surface">
        <Heading size="lg" color="fg.heading">
          Record a Test Result on this test case
        </Heading>
        <Flex gap={2} wrap="wrap" my={3}>
          {QUICK_RESPONSES.map(({ label, autoSubmit }) => (
            <Button
              key={label}
              size="xs"
              variant="outline"
              borderRadius="full"
              colorPalette={autoSubmit ? "success" : "brand"}
              disabled={isDraft || executeMutation.isPending}
              onClick={() => handleQuickResponse(label, autoSubmit)}
              title={
                autoSubmit
                  ? "Records a successful test right away"
                  : "Fills in the result so you can add details"
              }
            >
              {label}
            </Button>
          ))}
        </Flex>
        <Textarea
          ref={resultInputRef}
          placeholder="Observed behaviour (result)"
          value={resultText}
          onChange={(e) => setResultText(e.target.value)}
          mb="4"
        />
        <Box mb="4">
          <Text mb="2" fontSize="sm" fontWeight="semibold">
            Attach files (optional)
          </Text>
          <Input
            id="attachmentFile"
            type="file"
            multiple
            accept=".txt,.md,.pdf,.docx,.jpg,.jpeg,.png,.svg"
            ref={attachmentInputRef}
            onChange={(e) => setAttachmentFiles(Array.from(e.currentTarget.files || []))}
          />
          {attachmentFiles.length > 0 && (
            <Text mt="2" fontSize="sm" color="fg.muted">
              Selected files: {attachmentFiles.map(f => f.name).join(", ")}
            </Text>
          )}
        </Box>

        <Button
          type="button"
          variant="outline"
          colorPalette="success"
          onClick={() => executeMutation.mutate({ status: "passed" })}
          disabled={isDraft}
          loading={executeMutation.isPending}
        >
          Record Successful Test
        </Button>
        &nbsp;
        <Button
          type="button"
          variant="outline"
          colorPalette="danger"
          onClick={() => executeMutation.mutate({ status: "failed" })}
          loading={executeMutation.isPending}
          disabled={isDraft}
        >
          Record Failed Test
        </Button>
      </Container>
    </Box>
  );
}
