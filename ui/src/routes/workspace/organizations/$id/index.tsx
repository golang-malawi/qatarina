import { useEffect, useLayoutEffect, useMemo, useState } from "react";
import { createFileRoute, Link, useNavigate, useParams } from "@tanstack/react-router";
import { Badge, Box, Button, Card, Flex, Grid, Heading, HStack, Portal, Tabs, Text } from "@chakra-ui/react";
import countries from "i18n-iso-countries";
import enLocale from "i18n-iso-countries/langs/en.json";
import { useTranslation } from "react-i18next";
import { ErrorState, LoadingState } from "@/components/ui/page-states";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import { AccessAuditTable } from "@/components/access/AccessAuditTable";
import { useOrgAccess } from "@/hooks/useOrgAccess";
import { useDeleteOrgMutation, useGetOrgQuery, useOrgAccessAuditQuery } from "@/services/OrgsService";
import { apiErrorMessage } from "@/services/ProjectAccessService";
import { OrgMembers } from "./-OrgMembers";
import { OrgRoles } from "./-OrgRoles";
import { OrgProjects } from "./-OrgProjects";

countries.registerLocale(enLocale);

export const Route = createFileRoute("/workspace/organizations/$id/")({
  component: OrgDetailPage,
});

type JitTarget = {
  selector: string;
  title: string;
  body: string;
  alignCardLeft?: boolean;
};

type SpotlightBox = {
  top: number;
  left: number;
  bottom: number;
  right: number;
  width: number;
  height: number;
};

function isSameBox(a: SpotlightBox | null, b: SpotlightBox | null): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    Math.abs(a.top - b.top) < 0.5 &&
    Math.abs(a.left - b.left) < 0.5 &&
    Math.abs(a.width - b.width) < 0.5 &&
    Math.abs(a.height - b.height) < 0.5
  );
}

function useSpotlightRect(selector: string | null): SpotlightBox | null {
  const [rect, setRect] = useState<SpotlightBox | null>(null);

  useLayoutEffect(() => {
    if (!selector) {
      setRect((prev) => (prev === null ? prev : null));
      return;
    }

    let rafId = 0;
    let attempts = 0;

    const measure = () => {
      const el = document.querySelector(selector);
      if (!el) {
        if (attempts < 10) {
          attempts += 1;
          rafId = requestAnimationFrame(measure);
        } else {
          setRect((prev) => (prev === null ? prev : null));
        }
        return;
      }

      const domRect = el.getBoundingClientRect();
      if (domRect.width === 0 && domRect.height === 0 && attempts < 10) {
        attempts += 1;
        rafId = requestAnimationFrame(measure);
        return;
      }

      const next: SpotlightBox = {
        top: domRect.top,
        left: domRect.left,
        bottom: domRect.bottom,
        right: domRect.right,
        width: domRect.width,
        height: domRect.height,
      };

      setRect((prev) => (isSameBox(prev, next) ? prev : next));
    };

    measure();

    const targetEl = document.querySelector(selector);
    const ro = new ResizeObserver(measure);
    if (targetEl) ro.observe(targetEl);

    window.addEventListener("resize", measure);
    window.addEventListener("scroll", measure, true);

    return () => {
      cancelAnimationFrame(rafId);
      ro.disconnect();
      window.removeEventListener("resize", measure);
      window.removeEventListener("scroll", measure, true);
    };
  }, [selector]);

  return rect;
}

function OrgDetailPage() {
  const { t } = useTranslation();
  const { id } = useParams({ from: "/workspace/organizations/$id/" });
  const navigate = useNavigate();
  const { data: org, isLoading, isError, error } = useGetOrgQuery(id);
  const access = useOrgAccess(id);
  const deleteMutation = useDeleteOrgMutation();

  const [activeTab, setActiveTab] = useState("projects");
  const [jitOpen, setJitOpen] = useState(false);

  const canCreateProject = access.can("project.create");
  const canManageMembers = access.can("org.manage_members");
  const canManageRoles = access.can("org.manage_roles");
  const canUpdateOrg = access.can("org.update");
  const canDeleteOrg = access.can("org.delete");
  const isPersonal = Boolean(org?.is_personal);

  const storageKey = `onboarding.org_detail.v1.${id}.${activeTab}.seen`;

  const currentTarget: JitTarget | null = useMemo(() => {
    if (!jitOpen || !org) return null;

    if (activeTab === "projects") {
      if (canCreateProject) {
        return {
          selector: '[data-onboarding="org-create-project-btn"]',
          title: t("onboarding.org_projects.create.title", { defaultValue: "Create a Project" }),
          body: isPersonal
            ? t("onboarding.org_projects.create.personal_body", {
                defaultValue:
                  "Create projects under your personal organization. Personal organizations cannot be deleted on their own—only when your account is deleted.",
              })
            : t("onboarding.org_projects.create.team_body", {
                defaultValue:
                  "Create a project in this organization so members can collaborate on test cases, test plans, and runs.",
              }),
          alignCardLeft: true,
        };
      }
      return {
        selector: '[data-onboarding="org-tab-projects"]',
        title: t("onboarding.org_detail.projects.title", { defaultValue: "Organization Projects" }),
        body: t("onboarding.org_detail.projects.body", {
          defaultValue: "View projects belonging to this organization and open a project workspace.",
        }),
      };
    }

    if (activeTab === "members") {
      if (canManageMembers) {
        return {
          selector: '[data-onboarding="org-add-member-box"]',
          title: t("onboarding.org_members.add.title", { defaultValue: "Add Members & Assign Roles" }),
          body: t("onboarding.org_members.add.body", {
            defaultValue:
              "A member's role applies across every project in this organization. Personal organizations work the same way where collaborators are permitted.",
          }),
        };
      }
      return {
        selector: '[data-onboarding="org-tab-members"]',
        title: t("onboarding.org_detail.members.title", { defaultValue: "Organization Members" }),
        body: t("onboarding.org_detail.members.body", {
          defaultValue: "See who belongs to this organization and which role governs their access.",
        }),
      };
    }

    if (activeTab === "roles") {
      if (canManageRoles) {
        return {
          selector: '[data-onboarding="org-create-role-btn"]',
          title: t("onboarding.org_roles.create.title", { defaultValue: "Customize or Create Roles" }),
          body: t("onboarding.org_roles.create.body", {
            defaultValue:
              "Each role groups permissions across your organization. Predefined roles can be customized (except Owner), and you can add custom roles.",
          }),
          alignCardLeft: true,
        };
      }
      return {
        selector: '[data-onboarding="org-tab-roles"]',
        title: t("onboarding.org_detail.roles.title", { defaultValue: "Organization Roles" }),
        body: t("onboarding.org_detail.roles.body", {
          defaultValue: "Inspect the roles defined for this organization and the permissions each one grants.",
        }),
      };
    }

    return null;
  }, [jitOpen, org, activeTab, canCreateProject, canManageMembers, canManageRoles, isPersonal, t]);

  useEffect(() => {
    if (!org) return;
    const seen = localStorage.getItem(storageKey) === "true";
    const guidedTab = activeTab === "projects" || activeTab === "members" || activeTab === "roles";
    setJitOpen(!seen && guidedTab);
  }, [org, activeTab, storageKey]);

  const rect = useSpotlightRect(currentTarget?.selector ?? null);

  const dismissJit = () => {
    localStorage.setItem(storageKey, "true");
    setJitOpen(false);
  };

  if (isLoading || access.isLoading) return <LoadingState label={t("access.loading")} />;
  if (isError || !org) return <ErrorState title={t("organizations.not_found")} description={apiErrorMessage(error, "")} />;

  const handleDelete = async () => {
    const res = await deleteMutation.mutateAsync(id);
    if (res.error) {
      toaster.error({ title: t("organizations.delete.error_title"), description: apiErrorMessage(res.error, "") });
      return;
    }
    toaster.success({ title: t("organizations.delete.success", { name: org.name }) });
    await navigate({ to: "/workspace/organizations" });
  };

  return (
    <Box p={6}>
      <Flex justify="space-between" align={{ base: "start", md: "center" }} gap={3} mb={4} wrap="wrap">
        <Box>
          <HStack gap={2}>
            <Heading size="xl">{org.name}</Heading>
            {org.is_personal && (
              <Badge colorPalette="purple" variant="subtle">
                {t("organizations.personal")}
              </Badge>
            )}
          </HStack>
          <Text color="fg.muted" fontSize="sm">
            {access.role
              ? t("organizations.your_role", { role: access.role })
              : access.isSuperAdmin
                ? t("access.sidebar.super_admin")
                : ""}
          </Text>
        </Box>
        <HStack gap={2}>
          <Button size="sm" variant="ghost" onClick={() => setJitOpen(true)}>
            {t("onboarding.replay_guide", { defaultValue: "Guide" })}
          </Button>
          {canUpdateOrg && (
            <Link to="/workspace/organizations/$id/edit" params={{ id }}>
              <Button size="sm" variant="outline">
                {t("organizations.edit")}
              </Button>
            </Link>
          )}
          {canDeleteOrg && !org.is_personal && (
            <ConfirmDialog
              trigger={
                <Button size="sm" variant="outline" colorPalette="danger">
                  {t("organizations.delete")}
                </Button>
              }
              title={t("organizations.delete.confirm_title")}
              description={t("organizations.delete.confirm", { name: org.name })}
              confirmLabel={t("organizations.delete")}
              cancelLabel={t("common.cancel")}
              onConfirm={handleDelete}
            />
          )}
        </HStack>
      </Flex>

      <Tabs.Root
        value={activeTab}
        onValueChange={(e) => {
          setJitOpen(false);
          setActiveTab(e.value);
        }}
        lazyMount
      >
        <Tabs.List>
          <Tabs.Trigger
            value="projects"
            data-onboarding="org-tab-projects"
            className={jitOpen && activeTab === "projects" ? "onboarding-tab-glow" : undefined}
          >
            {t("organizations.tab.projects")} ({org.project_count})
          </Tabs.Trigger>
          <Tabs.Trigger
            value="members"
            data-onboarding="org-tab-members"
            className={jitOpen && activeTab === "members" ? "onboarding-tab-glow" : undefined}
          >
            {t("organizations.tab.members")} ({org.member_count})
          </Tabs.Trigger>
          <Tabs.Trigger
            value="roles"
            data-onboarding="org-tab-roles"
            className={jitOpen && activeTab === "roles" ? "onboarding-tab-glow" : undefined}
          >
            {t("organizations.tab.roles")}
          </Tabs.Trigger>
          {canManageMembers && <Tabs.Trigger value="history">{t("organizations.tab.history")}</Tabs.Trigger>}
          <Tabs.Trigger value="details">{t("organizations.tab.details")}</Tabs.Trigger>
        </Tabs.List>
        <Tabs.Content value="projects">
          <OrgProjects orgId={id} canCreate={canCreateProject} />
        </Tabs.Content>
        <Tabs.Content value="members">
          <OrgMembers orgId={id} />
        </Tabs.Content>
        <Tabs.Content value="roles">
          <OrgRoles orgId={id} />
        </Tabs.Content>
        <Tabs.Content value="history">
          <OrgHistory orgId={id} />
        </Tabs.Content>
        <Tabs.Content value="details">
          <OrgDetails org={org} />
        </Tabs.Content>
      </Tabs.Root>

      {currentTarget && rect && (
        <Portal>
          <Box
            className="onboarding-spotlight-ring"
            top={`${rect.top - 4}px`}
            left={`${rect.left - 4}px`}
            width={`${rect.width + 8}px`}
            height={`${rect.height + 8}px`}
          />
          <Card.Root
            position="fixed"
            top={`${Math.min(rect.bottom + 12, window.innerHeight - 210)}px`}
            left={`${
              currentTarget.alignCardLeft
                ? Math.max(16, Math.min(rect.right - 340, window.innerWidth - 356))
                : Math.max(16, Math.min(rect.left, window.innerWidth - 356))
            }px`}
            maxW="340px"
            zIndex="modal"
            shadow="lg"
            bg="bg.surface"
          >
            <Card.Body p={4}>
              <Heading size="sm" mb={1}>
                {currentTarget.title}
              </Heading>
              <Text fontSize="sm" color="fg.subtle" mb={3}>
                {currentTarget.body}
              </Text>
              <Flex justify="end">
                <Button size="xs" colorPalette="brand" onClick={dismissJit}>
                  {t("onboarding.done", { defaultValue: "Got it" })}
                </Button>
              </Flex>
            </Card.Body>
          </Card.Root>
        </Portal>
      )}
    </Box>
  );
}

function OrgDetails({ org }: { org: NonNullable<ReturnType<typeof useGetOrgQuery>["data"]> }) {
  const { t } = useTranslation();
  const field = (label: string, value?: string | number) => (
    <Box>
      <Text fontSize="sm" fontWeight="semibold" color="fg.muted">
        {label}
      </Text>
      <Text fontSize="md" mt={1}>
        {value || t("common.not_available")}
      </Text>
    </Box>
  );
  return (
    <Grid templateColumns={{ base: "1fr", md: "repeat(2, 1fr)" }} gap={8} mt={4}>
      {field(t("organizations.detail.address"), org.address)}
      {field(t("organizations.detail.country"), org.country ? countries.getName(org.country, "en") || org.country : "")}
      {field(t("organizations.detail.website"), org.website_url)}
      {field(t("organizations.detail.github"), org.github_url)}
      {field(t("organizations.detail.created_at"), org.created_at)}
      {field(t("organizations.detail.updated_at"), org.updated_at)}
    </Grid>
  );
}

const AUDIT_PAGE_SIZE = 20;

function OrgHistory({ orgId }: { orgId: string }) {
  const [page, setPage] = useState(1);
  const { data, isPending, isError } = useOrgAccessAuditQuery(orgId, page, AUDIT_PAGE_SIZE);
  return (
    <Box mt={4}>
      <AccessAuditTable
        entries={data?.entries ?? []}
        total={data?.pagination?.total ?? 0}
        page={page}
        pageSize={AUDIT_PAGE_SIZE}
        onPageChange={setPage}
        isPending={isPending}
        isError={isError}
      />
    </Box>
  );
}