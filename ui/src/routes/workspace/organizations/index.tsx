import { useEffect, useLayoutEffect, useState } from "react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import {
  Badge,
  Box,
  Button,
  Card,
  Flex,
  Heading,
  HStack,
  Portal,
  Table,
  Text,
} from "@chakra-ui/react";
import $api from "@/lib/api/query";
import { useTranslation } from "react-i18next";
import { useAuth } from "@/hooks/isLoggedIn";

export const Route = createFileRoute("/workspace/organizations/")({
  loader: ({ context: { queryClient } }) =>
    queryClient.ensureQueryData($api.queryOptions("get", "/v1/orgs")),
  component: OrgsPage,
});

type OrgStep = "personal" | "team" | null;

const STORAGE_KEY = "onboarding.orgs.v1.completed";

function useTargetRect(selector: string | null) {
  const [rect, setRect] = useState<DOMRect | null>(null);

  useLayoutEffect(() => {
    if (!selector) {
      setRect(null);
      return;
    }

    const update = () => {
      const el = document.querySelector(selector);
      if (!el) return;
      el.scrollIntoView({ block: "nearest", behavior: "smooth" });
      setRect(el.getBoundingClientRect());
    };

    update();
    const ro = new ResizeObserver(update);
    const target = document.querySelector(selector);
    if (target) ro.observe(target);

    window.addEventListener("resize", update);
    window.addEventListener("scroll", update, true);
    return () => {
      ro.disconnect();
      window.removeEventListener("resize", update);
      window.removeEventListener("scroll", update, true);
    };
  }, [selector]);

  return rect;
}

function OrgsPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const auth = useAuth();
  const currentUserId = auth.user?.user_id;
  const { data: { orgs = [] } = {} } = $api.useQuery("get", "/v1/orgs");

  const [step, setStep] = useState<OrgStep>(null);

  useEffect(() => {
    if (orgs.length === 0) return;
    const done = localStorage.getItem(STORAGE_KEY) === "true";
    if (!done) {
      setStep("personal");
    }
  }, [orgs.length]);

  const personalOrg = orgs.find(
    (o) => o.is_personal && Number(o.created_by) === Number(currentUserId),
  );
  const selector =
    step === "personal" && personalOrg
      ? `[data-onboarding="org-row-${personalOrg.id}"]`
      : step === "team"
        ? `[data-onboarding="create-org-btn"]`
        : null;

  const rect = useTargetRect(selector);

  const finishTour = () => {
    localStorage.setItem(STORAGE_KEY, "true");
    setStep(null);
  };

  return (
    <Box p={6}>
      <Flex justify="space-between" align="center" mb={4}>
        <Heading size="lg" color="fg.heading">
          {t("organizations.title")}
        </Heading>
        <HStack gap={2}>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => setStep("personal")}
          >
            {t("onboarding.replay_guide", { defaultValue: "Guide" })}
          </Button>
          <Link to="/workspace/organizations/new">
            <Button
              colorPalette="brand"
              data-onboarding="create-org-btn"
            >
              {t("organizations.create_button")}
            </Button>
          </Link>
        </HStack>
      </Flex>

      <Table.Root>
        <Table.Header>
          <Table.Row>
            <Table.ColumnHeader>{t("organizations.column.name")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.your_role")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.members")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.projects")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.actions")}</Table.ColumnHeader>
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {orgs.map((org) => {
            // A personal org is only "Personal" to the user who owns it. Anyone
            // else who was added to it is just a member.
            const isOwnPersonal =
              org.is_personal && Number(org.created_by) === Number(currentUserId);
            const isMemberOfOthersPersonal = org.is_personal && !isOwnPersonal;

            return (
              <Table.Row
                key={org.id}
                data-onboarding={`org-row-${org.id}`}
              >
                <Table.Cell>
                  <HStack gap={2}>
                    <Text>{org.name}</Text>
                    {isOwnPersonal && (
                      <Badge colorPalette="purple" variant="subtle">
                        {t("organizations.personal")}
                      </Badge>
                    )}
                    {isMemberOfOthersPersonal && org.role_name && (
                      <Badge colorPalette="gray" variant="subtle">
                        {t("organizations.member")}
                      </Badge>
                    )}
                  </HStack>
                </Table.Cell>
                <Table.Cell>{org.role_name || t("common.not_available")}</Table.Cell>
                <Table.Cell>{org.member_count}</Table.Cell>
                <Table.Cell>{org.project_count}</Table.Cell>
                <Table.Cell>
                  <Link to="/workspace/organizations/$id" params={{ id: String(org.id) }}>
                    <Button size="sm" colorPalette="brand" variant="outline">
                      {t("organizations.view")}
                    </Button>
                  </Link>
                </Table.Cell>
              </Table.Row>
            );
          })}
        </Table.Body>
      </Table.Root>

      {step && rect && (
        <Portal>
          {/* Dimmed backdrop */}
          <Box
            position="fixed"
            inset={0}
            bg="blackAlpha.500"
            zIndex="overlay"
            onClick={finishTour}
          />

          {/* Orbiting border glow highlight frame */}
          <Box
            className="onboarding-spotlight-ring"
            top={`${rect.top - 4}px`}
            left={`${rect.left - 4}px`}
            width={`${rect.width + 8}px`}
            height={`${rect.height + 8}px`}
          />

          {/* Contextual callout card */}
          <Card.Root
            position="fixed"
            top={`${Math.min(rect.bottom + 12, window.innerHeight - 220)}px`}
            left={`${Math.max(16, Math.min(rect.left, window.innerWidth - 380))}px`}
            maxW="360px"
            zIndex="modal"
            shadow="lg"
            bg="bg.surface"
          >
            <Card.Body p={4}>
              {step === "personal" ? (
                <>
                  <Heading size="sm" mb={1}>
                    {t("onboarding.orgs.personal.title", {
                      defaultValue: "Your Personal Organization",
                    })}
                  </Heading>
                  <Text fontSize="sm" color="fg.subtle" mb={3}>
                    {t("onboarding.orgs.personal.body", {
                      defaultValue:
                        "Every account includes a personal organization. It cannot be deleted on its own (only when your account is deleted), lets you create your own projects, and supports adding collaborators where allowed.",
                    })}
                  </Text>
                  <Flex justify="space-between" align="center">
                    <Button size="xs" variant="ghost" onClick={finishTour}>
                      {t("common.skip", { defaultValue: "Skip" })}
                    </Button>
                    <HStack gap={2}>
                      {personalOrg && (
                        <Button
                          size="xs"
                          variant="outline"
                          onClick={() => {
                            finishTour();
                            navigate({
                              to: "/workspace/organizations/$id",
                              params: { id: String(personalOrg.id) },
                            });
                          }}
                        >
                          {t("organizations.view")}
                        </Button>
                      )}
                      <Button
                        size="xs"
                        colorPalette="brand"
                        onClick={() => setStep("team")}
                      >
                        {t("common.next", { defaultValue: "Next" })}
                      </Button>
                    </HStack>
                  </Flex>
                </>
              ) : (
                <>
                  <Heading size="sm" mb={1}>
                    {t("onboarding.orgs.team.title", {
                      defaultValue: "Team & Professional Organizations",
                    })}
                  </Heading>
                  <Text fontSize="sm" color="fg.subtle" mb={3}>
                    {t("onboarding.orgs.team.body", {
                      defaultValue:
                        "Create separate organizations for teams or companies to invite members, share projects through custom roles, and manage org-level settings independently.",
                    })}
                  </Text>
                  <Flex justify="space-between" align="center">
                    <Button size="xs" variant="ghost" onClick={finishTour}>
                      {t("onboarding.done", { defaultValue: "Got it" })}
                    </Button>
                    <Button
                      size="xs"
                      colorPalette="brand"
                      onClick={() => {
                        finishTour();
                        navigate({ to: "/workspace/organizations/new" });
                      }}
                    >
                      {t("organizations.create_button")}
                    </Button>
                  </Flex>
                </>
              )}
            </Card.Body>
          </Card.Root>
        </Portal>
      )}
    </Box>
  );
}