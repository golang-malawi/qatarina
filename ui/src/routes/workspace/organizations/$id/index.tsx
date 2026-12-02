import { useState } from "react";
import { createFileRoute, Link, useNavigate, useParams } from "@tanstack/react-router";
import { Badge, Box, Button, Flex, Grid, Heading, HStack, Tabs, Text } from "@chakra-ui/react";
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

function OrgDetailPage() {
  const { t } = useTranslation();
  const { id } = useParams({ from: "/workspace/organizations/$id/" });
  const navigate = useNavigate();
  const { data: org, isLoading, isError, error } = useGetOrgQuery(id);
  const access = useOrgAccess(id);
  const deleteMutation = useDeleteOrgMutation();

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
          {access.can("org.update") && (
            <Link to="/workspace/organizations/$id/edit" params={{ id }}>
              <Button size="sm" variant="outline">
                {t("organizations.edit")}
              </Button>
            </Link>
          )}
          {access.can("org.delete") && !org.is_personal && (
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

      {org.is_personal && (
        <Text fontSize="sm" color="fg.muted" mb={4}>
          {t("organizations.personal_explainer")}
        </Text>
      )}

      <Tabs.Root defaultValue="projects" lazyMount>
        <Tabs.List>
          <Tabs.Trigger value="projects">
            {t("organizations.tab.projects")} ({org.project_count})
          </Tabs.Trigger>
          <Tabs.Trigger value="members">
            {t("organizations.tab.members")} ({org.member_count})
          </Tabs.Trigger>
          <Tabs.Trigger value="roles">{t("organizations.tab.roles")}</Tabs.Trigger>
          {access.can("org.manage_members") && <Tabs.Trigger value="history">{t("organizations.tab.history")}</Tabs.Trigger>}
          <Tabs.Trigger value="details">{t("organizations.tab.details")}</Tabs.Trigger>
        </Tabs.List>
        <Tabs.Content value="projects">
          <OrgProjects orgId={id} canCreate={access.can("project.create")} />
        </Tabs.Content>
        <Tabs.Content value="members">
          <OrgMembers orgId={id} isPersonal={org.is_personal === true} />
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
