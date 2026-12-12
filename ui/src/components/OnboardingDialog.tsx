import { useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { queryOptions, useQuery } from "@tanstack/react-query";
import {
  Badge,
  Box,
  Button,
  Circle,
  HStack,
  Icon,
  Stack,
  Text,
} from "@chakra-ui/react";
import { FiFolder, FiInbox, FiUsers } from "react-icons/fi";
import { AppDialog } from "@/components/ui/app-dialog";
import { useAuth } from "@/hooks/isLoggedIn";
import { useOrgsQuery } from "@/services/OrgsService";
import { findTestCaseInboxQueryOptions } from "@/data/queries/test-cases";
import { apiClient } from "@/lib/api/query";
import type { components } from "@/lib/api/v1";
import { useTranslation } from "react-i18next";
import type { IconType } from "react-icons";

const onboardingKey = (userId?: number) =>
  `qatarina.onboarding.complete.${userId ?? "current"}`;
const onboardingWorkKey = (userId: number) =>
  `qatarina.onboarding.seen-open-assignments.${userId}`;

type ProjectAccess = components["schemas"]["schema.ProjectAccessResponse"];

const onboardingProjectAccessQueryOptions = (userId: number) =>
  queryOptions({
    queryKey: ["onboarding", "project-access", userId],
    queryFn: async (): Promise<ProjectAccess[]> => {
      const projectsResponse = await apiClient.GET("/v1/projects");
      if (projectsResponse.error || !projectsResponse.data) {
        throw new Error("Unable to load onboarding projects");
      }

      const projectIds = (projectsResponse.data.projects ?? [])
        .map((project) => project.id)
        .filter((id): id is number => typeof id === "number");

      return Promise.all(
        projectIds.map(async (projectID) => {
          const accessResponse = await apiClient.GET(
            "/v1/projects/{projectID}/access",
            { params: { path: { projectID } } },
          );
          if (accessResponse.error || !accessResponse.data) {
            throw new Error(`Unable to load onboarding access for project ${projectID}`);
          }
          return accessResponse.data;
        }),
      );
    },
  });

function readCompletion(userId: number) {
  try {
    return localStorage.getItem(onboardingKey(userId)) === "true";
  } catch (error) {
    console.error("Unable to read onboarding completion", error);
    return false;
  }
}

function readSeenAssignmentCount(userId: number): number | null {
  try {
    const storedCount = localStorage.getItem(onboardingWorkKey(userId));
    if (storedCount === null) return null;
    const count = Number(storedCount);
    return Number.isSafeInteger(count) && count >= 0 ? count : null;
  } catch (error) {
    console.error("Unable to read onboarding assignment count", error);
    return null;
  }
}

function saveSeenAssignmentCount(userId: number, count: number) {
  try {
    localStorage.setItem(onboardingWorkKey(userId), String(count));
  } catch (error) {
    console.error("Unable to save onboarding assignment count", error);
  }
}

type OnboardingStep = {
  icon: IconType;
  title: string;
  description: string;
};

export function OnboardingDialog() {
  const { user } = useAuth();
  if (!user?.user_id) return null;

  return (
    <OnboardingExperience
      key={user.user_id}
      userId={user.user_id}
      displayName={user.displayName}
    />
  );
}

function OnboardingExperience({
  userId,
  displayName,
}: {
  userId: number;
  displayName?: string;
}) {
  const navigate = useNavigate();
  const { t } = useTranslation();
  const orgsQuery = useOrgsQuery(userId);
  const inboxQuery = useQuery(
    findTestCaseInboxQueryOptions(false, 1, 1, userId),
  );
  const [open, setOpen] = useState(false);
  const [step, setStep] = useState(0);
  const [completed, setCompleted] = useState(() => readCompletion(userId));

  const orgs = orgsQuery.data?.orgs ?? [];
  const teamOrgs = orgs.filter((org) => !org.is_personal);
  const inboxData = inboxQuery.data;
  const inboxCount =
    inboxData?.pagination?.total ?? inboxData?.test_cases?.length ?? 0;
  const shouldLoadProjectAccess =
    !completed && inboxQuery.isSuccess && inboxCount === 0;
  const projectAccessQuery = useQuery({
    ...onboardingProjectAccessQueryOptions(userId),
    enabled: shouldLoadProjectAccess,
  });
  const hasProjectViewerRole = projectAccessQuery.data?.some(
    (access) =>
      !access.is_personal_org &&
      Boolean(access.collaborator_role) &&
      access.permissions.length === 1 &&
      access.permissions[0] === "project.view",
  );
  const isTester = inboxCount > 0 || hasProjectViewerRole;
  const roleDataFailed =
    orgsQuery.isError ||
    inboxQuery.isError ||
    (shouldLoadProjectAccess && projectAccessQuery.isError);
  const roleDataError =
    orgsQuery.error ??
    inboxQuery.error ??
    (shouldLoadProjectAccess ? projectAccessQuery.error : null);
  const roleDataReady =
    orgsQuery.isSuccess &&
    inboxQuery.isSuccess &&
    (!shouldLoadProjectAccess || projectAccessQuery.isSuccess);

  useEffect(() => {
    if (roleDataFailed) {
      console.error("Unable to resolve onboarding role data", roleDataError);
      setOpen(false);
      return;
    }
    if (!roleDataReady) return;

    const seenCount = readSeenAssignmentCount(userId);
    if (completed && seenCount === null) {
      saveSeenAssignmentCount(userId, inboxCount);
      setOpen(false);
      return;
    }

    const hasNewAssignments = inboxCount > (seenCount ?? 0);
    setOpen(!completed || hasNewAssignments);
    if (hasNewAssignments || (seenCount !== null && inboxCount < seenCount)) {
      saveSeenAssignmentCount(userId, inboxCount);
    }
  }, [
    completed,
    inboxCount,
    roleDataError,
    roleDataFailed,
    roleDataReady,
    userId,
  ]);

  const complete = () => {
    try {
      localStorage.setItem(onboardingKey(userId), "true");
    } catch (error) {
      console.error("Unable to save onboarding completion", error);
    } finally {
      setCompleted(true);
      setOpen(false);
    }
  };

  const close = () => {
    complete();
  };

  const testerSteps: OnboardingStep[] = [
    {
      icon: FiInbox,
      title: displayName
        ? t("onboarding.welcome_named", { name: displayName })
        : t("onboarding.welcome"),
      description: t("onboarding.tester.welcome_description"),
    },
    {
      icon: FiFolder,
      title: t("onboarding.tester.assignment_title"),
      description:
        inboxCount > 0
          ? t("onboarding.tester.assignments_open", { count: inboxCount })
          : t("onboarding.tester.inbox_description"),
    },
    {
      icon: FiUsers,
      title: t("onboarding.tester.focus_title"),
      description: t("onboarding.tester.focus_description"),
    },
  ];

  const managerSteps: OnboardingStep[] = [
    {
      icon: FiUsers,
      title: displayName
        ? t("onboarding.welcome_named", { name: displayName })
        : t("onboarding.welcome"),
      description: t("onboarding.manager.welcome_description"),
    },
    {
      icon: FiFolder,
      title:
        teamOrgs.length > 0
          ? t("onboarding.manager.organizations_title")
          : t("onboarding.manager.create_or_join_title"),
      description:
        teamOrgs.length > 0
          ? t("onboarding.manager.organizations", {
              count: teamOrgs.length,
              names: teamOrgs.map((org) => org.name).filter(Boolean).join(", "),
            })
          : t("onboarding.manager.create_or_join_description"),
    },
    {
      icon: FiInbox,
      title: t("onboarding.manager.testing_title"),
      description: t("onboarding.manager.testing_description"),
    },
  ];

  const steps = isTester ? testerSteps : managerSteps;
  const current = steps[Math.min(step, steps.length - 1)];
  const isLast = step === steps.length - 1;

  const goToMainArea = () => {
    complete();
    void navigate({
      to: isTester
        ? "/workspace/test-cases/inbox"
        : "/workspace/projects",
    });
  };

  return (
    <AppDialog
      open={open}
      onOpenChange={(details) => {
        if (!details.open) close();
      }}
      title={t("onboarding.title")}
      showCloseTrigger
      onClose={close}
      closeButtonLabel={t("onboarding.closeButtonLabel")}
      footer={
        <HStack w="full" justify="space-between">
          <Button variant="ghost" size="sm" onClick={close}>
            {t("onboarding.skip")}
          </Button>
          <HStack>
            {step > 0 && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setStep((value) => value - 1)}
              >
                {t("onboarding.back")}
              </Button>
            )}
            <Button
              colorPalette="brand"
              size="sm"
              onClick={isLast ? goToMainArea : () => setStep((value) => value + 1)}
            >
              {isLast
                ? isTester
                  ? t("onboarding.openInbox")
                  : t("onboarding.openProjects")
                : t("onboarding.next")}
            </Button>
          </HStack>
        </HStack>
      }
    >
      <Stack gap={5}>
        <HStack gap={4} align="start">
          <Circle
            size="12"
            bg="brand.subtle"
            color="brand.fg"
            flexShrink={0}
          >
            <Icon as={current.icon} boxSize="5" />
          </Circle>
          <Stack gap={2}>
            <Badge alignSelf="start" colorPalette="brand" variant="subtle">
              {t("onboarding.progress", {
                current: step + 1,
                total: steps.length,
              })}
            </Badge>
            <Text fontSize="lg" fontWeight="bold" color="fg.heading">
              {current.title}
            </Text>
            <Text color="fg.muted">{current.description}</Text>
          </Stack>
        </HStack>
        <HStack gap={2}>
          {steps.map((item, index) => (
            <Box
              key={item.title}
              h="1"
              flex="1"
              borderRadius="full"
              bg={index <= step ? "brand.solid" : "border.subtle"}
            />
          ))}
        </HStack>
      </Stack>
    </AppDialog>
  );
}
