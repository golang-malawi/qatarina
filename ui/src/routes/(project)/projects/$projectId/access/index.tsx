import { useState } from "react";
import { Badge, Box, Button, Flex, HStack, Stack, Table, Text } from "@chakra-ui/react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { FiGlobe, FiLock, FiShield } from "react-icons/fi";
import { PageHeaderCard } from "@/components/ui/page-header-card";
import { ErrorState, LoadingState } from "@/components/ui/page-states";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import { AccessAuditTable } from "@/components/access/AccessAuditTable";
import { RoleSelect, UserSelect } from "@/components/access/pickers";
import { useAuth } from "@/hooks/isLoggedIn";
import { useProjectAccess } from "@/hooks/useProjectAccess";
import type { OrgRole } from "@/services/OrgsService";
import {
  ProjectCollaborator,
  apiErrorMessage,
  useAddProjectCollaboratorMutation,
  useProjectAccessAuditQuery,
  useProjectCollaboratorsQuery,
  useProjectRolesQuery,
  useRemoveProjectCollaboratorMutation,
  useUpdateProjectCollaboratorRoleMutation,
} from "@/services/ProjectAccessService";

export const Route = createFileRoute("/(project)/projects/$projectId/access/")({
  component: ProjectAccessPage,
});

/**
 * Who can use this project: everyone in its organization (by their
 * organization role), plus collaborators added to this project only.
 */
function ProjectAccessPage() {
  const { t } = useTranslation();
  const { projectId } = Route.useParams();
  const projectID = Number(projectId);
  const access = useProjectAccess(projectId);
  const collaboratorsQuery = useProjectCollaboratorsQuery(projectID);
  const rolesQuery = useProjectRolesQuery(projectID);
  const canManage = access.can("project.manage_access");

  if (access.isLoading || collaboratorsQuery.isPending) return <LoadingState label={t("access.loading")} />;
  if (collaboratorsQuery.isError) {
    return <ErrorState title={t("access.error.load")} description={apiErrorMessage(collaboratorsQuery.error, "")} />;
  }

  const collaborators = collaboratorsQuery.data?.collaborators ?? [];
  const roles = rolesQuery.data?.roles ?? [];

  return (
    <Box p={6}>
      <PageHeaderCard
        title={t("access.project.title")}
        description={t("access.project.description")}
        icon={FiShield}
        badges={
          <Badge colorPalette={access.isPublic ? "green" : "orange"} variant="subtle">
            {access.isPublic ? <FiGlobe /> : <FiLock />}
            {access.isPublic ? t("access.visibility.public") : t("access.visibility.private")}
          </Badge>
        }
      />

      <Stack gap={8}>
        <OrgSummary
          orgId={access.orgId}
          orgName={access.orgName}
          isPersonal={access.isPersonalOrg}
          orgRole={access.orgRole}
          collaboratorRole={access.collaboratorRole}
        />
        {canManage && <AddCollaborator projectID={projectID} roles={roles} collaborators={collaborators} />}
        <CollaboratorsTable projectID={projectID} collaborators={collaborators} roles={roles} canManage={canManage} />
        {canManage && <ProjectAudit projectID={projectID} />}
      </Stack>
    </Box>
  );
}

function OrgSummary({
  orgId,
  orgName,
  isPersonal,
  orgRole,
  collaboratorRole,
}: {
  orgId?: number;
  orgName: string;
  isPersonal: boolean;
  orgRole: string;
  collaboratorRole: string;
}) {
  const { t } = useTranslation();
  return (
    <Box border="sm" borderColor="border.subtle" borderRadius="lg" p={4} bg="bg.surface">
      <Text fontWeight="semibold" mb={1}>
        {isPersonal ? t("access.project.personal_org", { name: orgName }) : t("access.project.team_org", { name: orgName })}
      </Text>
      <Text fontSize="sm" color="fg.muted" mb={2}>
        {t("access.project.org_explainer")}
      </Text>
      <HStack gap={3} wrap="wrap">
        {orgRole && <Badge variant="subtle">{t("access.your_org_role", { role: orgRole })}</Badge>}
        {collaboratorRole && <Badge variant="outline">{t("access.your_collaborator_role", { role: collaboratorRole })}</Badge>}
        {orgRole && orgId ? (
          <Link to="/workspace/organizations/$id" params={{ id: String(orgId) }}>
            <Button size="xs" variant="outline">
              {t("access.project.open_org")}
            </Button>
          </Link>
        ) : null}
      </HStack>
    </Box>
  );
}

function useInvalidateProjectAccess() {
  const queryClient = useQueryClient();
  return () => {
    for (const path of [
      "/v1/projects/{projectID}/collaborators",
      "/v1/projects/{projectID}/access",
      "/v1/projects/{projectID}/access-audit",
      "/v1/projects/{projectID}/testers",
    ]) {
      queryClient.invalidateQueries({ queryKey: ["get", path] });
    }
  };
}

function AddCollaborator({
  projectID,
  roles,
  collaborators,
}: {
  projectID: number;
  roles: OrgRole[];
  collaborators: ProjectCollaborator[];
}) {
  const { t } = useTranslation();
  const addMutation = useAddProjectCollaboratorMutation();
  const invalidate = useInvalidateProjectAccess();
  const [userId, setUserId] = useState("");
  const viewer = roles.find((r) => r.key === "viewer");
  const [roleId, setRoleId] = useState<number | "">("");
  const chosenRole = roleId === "" ? viewer?.id ?? "" : roleId;

  const handleAdd = async () => {
    if (!userId || chosenRole === "") return;
    try {
      await addMutation.mutateAsync({
        params: { path: { projectID } },
        body: { user_id: Number(userId), role_id: chosenRole },
      });
      toaster.success({ title: t("access.collaborators.add_success") });
      setUserId("");
      invalidate();
    } catch (err) {
      toaster.error({ title: t("access.collaborators.add_error"), description: apiErrorMessage(err, "") });
    }
  };

  return (
    <Box border="sm" borderColor="border.subtle" borderRadius="lg" p={4} bg="bg.surface">
      <Text fontWeight="semibold" mb={1}>
        {t("access.collaborators.add_title")}
      </Text>
      <Text fontSize="sm" color="fg.muted" mb={3}>
        {t("access.collaborators.add_description")}
      </Text>
      <Flex gap={3} direction={{ base: "column", md: "row" }}>
        <UserSelect value={userId} onChange={setUserId} excludeIds={collaborators.map((c) => c.user_id)} />
        <RoleSelect roles={roles.filter((r) => !r.is_owner)} value={chosenRole} onChange={setRoleId} />
        <Button size="sm" colorPalette="brand" onClick={handleAdd} disabled={!userId} loading={addMutation.isPending}>
          {t("access.collaborators.add_button")}
        </Button>
      </Flex>
    </Box>
  );
}

function CollaboratorsTable({
  projectID,
  collaborators,
  roles,
  canManage,
}: {
  projectID: number;
  collaborators: ProjectCollaborator[];
  roles: OrgRole[];
  canManage: boolean;
}) {
  const { t } = useTranslation();
  const { user } = useAuth();
  const navigate = useNavigate();
  const invalidate = useInvalidateProjectAccess();
  const updateRole = useUpdateProjectCollaboratorRoleMutation();
  const removeMutation = useRemoveProjectCollaboratorMutation();

  const handleRoleChange = async (c: ProjectCollaborator, roleId: number) => {
    try {
      await updateRole.mutateAsync({
        params: { path: { projectID, userID: c.user_id } },
        body: { role_id: roleId },
      });
      toaster.success({ title: t("access.role_changed") });
      invalidate();
    } catch (err) {
      toaster.error({ title: t("access.role_change_error"), description: apiErrorMessage(err, "") });
    }
  };

  const handleRemove = async (c: ProjectCollaborator) => {
    const leaving = c.user_id === user?.user_id;
    try {
      await removeMutation.mutateAsync({ params: { path: { projectID, userID: c.user_id } }, body: {} });
      toaster.success({ title: leaving ? t("access.collaborators.left") : t("access.collaborators.removed") });
      if (leaving) {
        await navigate({ to: "/workspace/projects" });
        return;
      }
      invalidate();
    } catch (err) {
      toaster.error({ title: t("access.collaborators.remove_error"), description: apiErrorMessage(err, "") });
    }
  };

  return (
    <Box>
      <Text fontWeight="semibold" mb={2}>
        {t("access.collaborators.title")} ({collaborators.length})
      </Text>
      {collaborators.length === 0 ? (
        <Text color="fg.muted">{t("access.collaborators.empty")}</Text>
      ) : (
        <Table.Root size="md">
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader>{t("access.name")}</Table.ColumnHeader>
              <Table.ColumnHeader>{t("access.email")}</Table.ColumnHeader>
              <Table.ColumnHeader>{t("access.role")}</Table.ColumnHeader>
              <Table.ColumnHeader>{t("access.actions")}</Table.ColumnHeader>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {collaborators.map((c) => {
              const isSelf = c.user_id === user?.user_id;
              return (
                <Table.Row key={c.id}>
                  <Table.Cell>
                    <HStack gap={2}>
                      <Text>{c.display_name || c.email}</Text>
                      {isSelf && <Badge variant="outline">{t("access.you")}</Badge>}
                      {c.user_deleted && <Badge colorPalette="gray">{t("access.deleted_user")}</Badge>}
                    </HStack>
                  </Table.Cell>
                  <Table.Cell>{c.email}</Table.Cell>
                  <Table.Cell>
                    {canManage ? (
                      <RoleSelect
                        roles={roles.filter((r) => !r.is_owner)}
                        value={c.role_id}
                        onChange={(roleId) => handleRoleChange(c, roleId)}
                        disabled={updateRole.isPending}
                      />
                    ) : (
                      <Badge variant="subtle">{c.role_name}</Badge>
                    )}
                  </Table.Cell>
                  <Table.Cell>
                    {(canManage || isSelf) && (
                      <ConfirmDialog
                        trigger={
                          <Button size="xs" variant="outline" colorPalette="danger">
                            {isSelf ? t("access.collaborators.leave") : t("access.remove")}
                          </Button>
                        }
                        title={isSelf ? t("access.collaborators.leave") : t("access.collaborators.remove_title")}
                        description={
                          isSelf
                            ? t("access.collaborators.leave_confirm")
                            : t("access.collaborators.remove_confirm", { name: c.display_name || c.email })
                        }
                        confirmLabel={isSelf ? t("access.collaborators.leave") : t("access.remove")}
                        cancelLabel={t("common.cancel")}
                        onConfirm={() => handleRemove(c)}
                      />
                    )}
                  </Table.Cell>
                </Table.Row>
              );
            })}
          </Table.Body>
        </Table.Root>
      )}
    </Box>
  );
}

const AUDIT_PAGE_SIZE = 20;

function ProjectAudit({ projectID }: { projectID: number }) {
  const [page, setPage] = useState(1);
  const { data, isPending, isError } = useProjectAccessAuditQuery(projectID, page, AUDIT_PAGE_SIZE);
  return (
    <AccessAuditTable
      entries={data?.entries ?? []}
      total={data?.pagination?.total ?? 0}
      page={page}
      pageSize={AUDIT_PAGE_SIZE}
      onPageChange={setPage}
      isPending={isPending}
      isError={isError}
    />
  );
}
