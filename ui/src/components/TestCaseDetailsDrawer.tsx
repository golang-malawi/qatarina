import React from "react";
import {
  Badge,
  Box,
  CloseButton,
  Drawer,
  Flex,
  Portal,
  Separator,
  Spinner,
  Text,
  Wrap,
  WrapItem,
} from "@chakra-ui/react";
import type { components } from "@/lib/api/v1";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { useTranslation } from "react-i18next";
import { MarkdownChecklist } from "@/components/MarkdownChecklist";
import { useChecklistState } from "@/lib/markdown-checklist";
import {
  descriptionChecklistKey,
  preconditionsChecklistKey,
} from "@/lib/preconditions-checklist";

const componentsWithoutImages: Components = { img: () => null };

// Expected result is not part of the standalone test-case response.
export type TestCaseDetails = Pick<
  components["schemas"]["schema.TestCaseResponse"],
  | "id"
  | "code"
  | "title"
  | "kind"
  | "status"
  | "priority"
  | "tags"
  | "preconditions"
  | "description"
> & {
  expected_result?: string;
};

interface TestCaseDetailsDrawerProps {
  testCase?: TestCaseDetails | null;
  projectName?: string;
  environmentName?: string;
  environmentLabel?: string;
  showEnvironmentWhenUnavailable?: boolean;
  expectedResultUnavailable?: boolean;
  onClose: () => void;
  isLoading?: boolean;
  isError?: boolean;
  isCurrentTestCase?: boolean;
  // With a user id the checklists can be ticked, and the ticks are shared with the
  // inbox test case view. Without one they are read only.
  checklistUserId?: number;
  readOnly?: boolean;
}

// Tickable markdown checklist whose ticks are shared with the inbox test case view
function SharedChecklist({
  storageKey,
  markdown,
  readOnly,
  itemLabel,
  disableImages,
}: {
  storageKey: string;
  markdown: string;
  readOnly?: boolean;
  itemLabel?: string;
  disableImages?: boolean;
}) {
  const checklist = useChecklistState(storageKey, markdown);
  return (
    <MarkdownChecklist
      markdown={markdown}
      checked={checklist.checked}
      onToggle={readOnly ? undefined : checklist.toggle}
      onReset={checklist.reset}
      itemLabel={itemLabel}
      disableImages={disableImages}
    />
  );
}

function Checklist({
  markdown,
  storageKey,
  readOnly,
  itemLabel,
  disableImages,
}: {
  markdown: string;
  storageKey?: string;
  readOnly?: boolean;
  itemLabel?: string;
  disableImages?: boolean;
}) {
  if (!storageKey) {
    return (
      <MarkdownChecklist
        markdown={markdown}
        itemLabel={itemLabel}
        disableImages={disableImages}
      />
    );
  }
  return (
    <SharedChecklist
      storageKey={storageKey}
      markdown={markdown}
      readOnly={readOnly}
      itemLabel={itemLabel}
      disableImages={disableImages}
    />
  );
}

function FieldLabel({ children }: { children: React.ReactNode }) {
  return (
    <Text fontWeight="bold" fontSize="xs" color="fg.muted" mb={1}>
      {children}
    </Text>
  );
}

// Side drawer with a test case's description, steps, preconditions and expected result
export function TestCaseDetailsDrawer({
  testCase,
  projectName,
  environmentName,
  environmentLabel,
  showEnvironmentWhenUnavailable = true,
  expectedResultUnavailable = false,
  onClose,
  isLoading = false,
  isError = false,
  isCurrentTestCase = false,
  checklistUserId,
  readOnly = false,
}: TestCaseDetailsDrawerProps) {
  const { t } = useTranslation();
  const canShareTicks = checklistUserId !== undefined && Boolean(testCase?.id);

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
                  {isCurrentTestCase
                    ? t("test_cases.sheet_view.current_case_title", "Current Test Case")
                    : t("test_cases.sheet_view.details_title", "Test Case Details")}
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
              {isCurrentTestCase && (
                <Text fontSize="sm" color="fg.muted">
                  {t(
                    "test_cases.sheet_view.current_case_notice",
                    "This is the current test case, which may have changed since the run was recorded. Use View details to review the recorded run evidence.",
                  )}
                </Text>
              )}
              {isLoading ? (
                <Flex justify="center" py={8}>
                  <Spinner />
                </Flex>
              ) : isError || !testCase ? (
                <Text fontSize="sm" color="fg.muted">
                  {t("test_cases.details.load_error", "Could not load the test case details.")}
                </Text>
              ) : (
                <>
                  {/* Code & Title Header */}
                  <Box>
                    <Flex align="center" gap={2} mb={1}>
                      {testCase.code && (
                        <Badge variant="outline" colorPalette="gray" size="sm">
                          {testCase.code}
                        </Badge>
                      )}
                      {testCase.kind && (
                        <Badge variant="solid" colorPalette="purple" size="sm">
                          {testCase.kind}
                        </Badge>
                      )}
                    </Flex>
                    <Text fontWeight="semibold" fontSize="md" color="fg.heading">
                      {testCase.title}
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
                        {projectName ?? t("common.unknown", "Unknown")}
                      </Text>
                    </Box>

                    {(environmentName !== undefined || showEnvironmentWhenUnavailable) && (
                      <Box>
                        <Text fontWeight="bold" fontSize="xs" color="fg.muted">
                          {(environmentLabel ??
                            t(
                              isCurrentTestCase
                                ? "test_cases.sheet_view.case_environment"
                                : "test_cases.column.environment",
                              isCurrentTestCase ? "Test Case Environment" : "ENVIRONMENT",
                            )).toUpperCase()}
                        </Text>
                        <Text fontSize="sm" color="fg">
                          {environmentName ?? t("test_cases.sheet_view.not_specified", "Not specified")}
                        </Text>
                      </Box>
                    )}

                    {testCase.status && (
                      <Box>
                        <Text fontWeight="bold" fontSize="xs" color="fg.muted">
                          {t("test_cases.column.status", "STATUS").toUpperCase()}
                        </Text>
                        <Badge variant="subtle" colorPalette="blue" size="xs">
                          {testCase.status}
                        </Badge>
                      </Box>
                    )}

                    {testCase.priority && (
                      <Box>
                        <Text fontWeight="bold" fontSize="xs" color="fg.muted">
                          {t("test_cases.column.priority", "PRIORITY").toUpperCase()}
                        </Text>
                        <Badge variant="subtle" colorPalette="orange" size="xs">
                          {testCase.priority}
                        </Badge>
                      </Box>
                    )}
                  </Box>

                  {/* Tags */}
                  {(testCase.tags?.length ?? 0) > 0 && (
                    <Box>
                      <FieldLabel>{t("test_cases.details.tags", "TAGS")}</FieldLabel>
                      <Wrap gap={1}>
                        {testCase.tags!.map((tag, idx) => (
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

                  {/* Preconditions with Markdown Support */}
                  {testCase.preconditions && (
                    <Box>
                      <FieldLabel>
                        {t("test_cases.details.preconditions", "PRECONDITIONS")}
                      </FieldLabel>
                      <Box color="fg" fontSize="sm">
                        <Checklist
                          markdown={testCase.preconditions}
                          storageKey={
                            canShareTicks
                              ? preconditionsChecklistKey(checklistUserId, testCase.id!)
                              : undefined
                          }
                          readOnly={readOnly}
                          disableImages={isCurrentTestCase}
                          itemLabel="preconditions"
                        />
                      </Box>
                    </Box>
                  )}

                  {/* Description & Steps with Markdown Support */}
                  <Box flex="1">
                    <FieldLabel>
                      {t("test_cases.sheet_view.description_and_steps", "DESCRIPTION & STEPS")}
                    </FieldLabel>
                    {testCase.description ? (
                      <Box color="fg" fontSize="sm">
                        <Checklist
                          markdown={testCase.description}
                          storageKey={
                            canShareTicks
                              ? descriptionChecklistKey(checklistUserId, testCase.id!)
                              : undefined
                          }
                          readOnly={readOnly}
                          disableImages={isCurrentTestCase}
                        />
                      </Box>
                    ) : (
                      <Text fontSize="sm" color="fg.muted">
                        {t("test_cases.sheet_view.no_steps", "No detailed steps provided.")}
                      </Text>
                    )}
                  </Box>

                  {/* Expected Result with Markdown Support */}
                  {(testCase.expected_result !== undefined || expectedResultUnavailable) && (
                    <Box>
                      <FieldLabel>
                        {t("test_cases.details.expected_result", "EXPECTED RESULT")}
                      </FieldLabel>
                      {testCase.expected_result ? (
                        <Box color="fg" fontSize="sm">
                          <ReactMarkdown
                            remarkPlugins={[remarkGfm]}
                            components={
                              isCurrentTestCase ? componentsWithoutImages : undefined
                            }
                          >
                            {testCase.expected_result}
                          </ReactMarkdown>
                        </Box>
                      ) : (
                        <Text fontSize="sm" color="fg.muted">
                          {testCase.expected_result !== undefined
                            ? t("test_cases.details.expected_result_not_specified", "Not specified")
                            : t(
                                "test_cases.details.expected_result_unavailable",
                                "Unavailable from the current test case endpoint",
                              )}
                        </Text>
                      )}
                    </Box>
                  )}
                </>
              )}
            </Drawer.Body>
          </Drawer.Content>
        </Drawer.Positioner>
      </Portal>
    </Drawer.Root>
  );
}
