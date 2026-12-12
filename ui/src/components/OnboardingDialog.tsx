import { useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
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
import type { IconType } from "react-icons";

const onboardingKey = (userId?: number) =>
  `qatarina.onboarding.complete.${userId ?? "current"}`;

type OnboardingStep = {
  icon: IconType;
  title: string;
  description: string;
};

export function OnboardingDialog() {
  const { user } = useAuth();
  if (!user?.user_id) return null;

  return <OnboardingExperience userId={user.user_id} displayName={user.displayName} />;
}

function OnboardingExperience({
  userId,
  displayName,
}: {
  userId: number;
  displayName?: string;
}) {
  const navigate = useNavigate();
  const { data: orgsData } = useOrgsQuery();
  const { data: inboxData } = useQuery(
    findTestCaseInboxQueryOptions(false, 1, 1),
  );
  const [open, setOpen] = useState(false);
  const [step, setStep] = useState(0);

  const orgs = orgsData?.orgs ?? [];
  const teamOrgs = orgs.filter((org) => !org.is_personal);
  const inboxCount =
    inboxData?.pagination?.total ?? inboxData?.test_cases?.length ?? 0;
  const hasViewerRole = orgs.some(
    (org) =>
      org.role_name?.toLowerCase() === "viewer" ||
      org.role_name?.toLowerCase() === "tester",
  );
  const isTester = inboxCount > 0 || hasViewerRole;

  useEffect(() => {
    const complete = localStorage.getItem(onboardingKey(userId));
    setOpen(complete !== "true");
  }, [userId]);

  const complete = () => {
    localStorage.setItem(onboardingKey(userId), "true");
    setOpen(false);
  };

  const close = () => {
    complete();
  };

  const testerSteps: OnboardingStep[] = [
    {
      icon: FiInbox,
      title: `Welcome${displayName ? `, ${displayName}` : ""}`,
      description:
        "You have been added to Qatarina as a tester. Your work is organized around test assignments, so you can start with what needs attention.",
    },
    {
      icon: FiFolder,
      title: "Understand your assignment",
      description:
        inboxCount > 0
          ? `You have ${inboxCount} open test assignment${inboxCount === 1 ? "" : "s"}. An assignment belongs to a project and test plan; the inbox keeps those tasks together.`
          : "Open the Inbox to see test cases assigned to you. Each item shows the project, test plan, and steps to follow.",
    },
    {
      icon: FiUsers,
      title: "Focus on testing",
      description:
        "Open a test case, follow its steps, and record Passed or Failed. You do not need to manage organizations or invite users unless someone asks you to.",
    },
  ];

  const managerSteps: OnboardingStep[] = [
    {
      icon: FiUsers,
      title: `Welcome${displayName ? `, ${displayName}` : ""}`,
      description:
        "Qatarina is ready for you. We created a personal organization for your own projects and added you to the organizations available to your account.",
    },
    {
      icon: FiFolder,
      title: teamOrgs.length > 0 ? "Your organizations" : "Create or join work",
      description:
        teamOrgs.length > 0
          ? `Your team organization${teamOrgs.length === 1 ? " is" : "s are"} ${teamOrgs.map((org) => org.name).filter(Boolean).join(", ")}. Open an organization to see its projects, members, and roles.`
          : "Create a team organization when you want to share projects with other people. Personal projects remain in your personal organization.",
    },
    {
      icon: FiInbox,
      title: "Plan and run testing",
      description:
        "Create a project, add test cases, build a test plan, and assign testers. They will receive the work in their Inbox.",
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
      title="Getting started"
      showCloseTrigger
      onClose={close}
      footer={
        <HStack w="full" justify="space-between">
          <Button variant="ghost" size="sm" onClick={close}>
            Skip for now
          </Button>
          <HStack>
            {step > 0 && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => setStep((value) => value - 1)}
              >
                Back
              </Button>
            )}
            <Button
              colorPalette="brand"
              size="sm"
              onClick={isLast ? goToMainArea : () => setStep((value) => value + 1)}
            >
              {isLast ? (isTester ? "Open Inbox" : "Open Projects") : "Next"}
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
              Step {step + 1} of {steps.length}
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
