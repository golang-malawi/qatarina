import { useMemo, useState } from "react";
import {
  Badge,
  Box,
  Button,
  Flex,
  HStack,
  NativeSelect,
  Stack,
  Table,
  Text,
} from "@chakra-ui/react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { FiGlobe, FiLock, FiUsers } from "react-icons/fi";
import { PageHeaderCard } from "@/components/ui/page-header-card";
import { ErrorState, LoadingState } from "@/components/ui/page-states";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import { useAuth } from "@/hooks/isLoggedIn";
import { useProjectAccess } from "@/hooks/useProjectAccess";
import { useUsersQuery } from "@/services/UserService";
import {
  PROJECT_ROLES,
  ProjectMember,
  ProjectRole,
  apiErrorMessage,
  useAddProjectMemberMutation,
  useProjectMembersQuery,
  useRemoveProjectMemberMutation,
  useUpdateProjectMemberRoleMutation,
} from "@/services/ProjectAccessService";
import { AccessAuditLog } from "./-AccessAuditLog";

export const Route = createFileRoute("/(project)/projects/$projectId/members/")({
  component: ProjectMembersPage,
});

function ProjectMembersPage() {
  const { t } = useTranslation();
  const { projectId } = Route.useParams();
  const projectID = Number(projectId);
  const access = useProjectAccess(projectId);
  const { data, isPending, isError, error } = useProjectMembersQuery(projectID);

  if (isPending) return <LoadingState label={t("members.loading")} />;
  if (isError) {
    return <ErrorState title={t("members.error.load")} description={apiErrorMessage(error, "")} />;
  }

  const members = data?.members ?? [];

  return (
    <Box p={6}>
      <PageHeaderCard
        title={t("members.title")}
        description={t("members.description")}
        icon={FiUsers}
        badges={
          <Badge colorPalette={access.isPublic ? "green" : "orange"} variant="subtle">
            {access.isPublic ? <FiGlobe /> : <FiLock />}
            {access.isPublic ? t("members.visibility.public") : t("members.visibility.private")}
          </Badge>
        }
      />

      <Stack gap={8}>
        {access.canAdmin && <AddMemberForm projectID={projectID} members={members} />}
        <MembersTable projectID={projectID} members={members} canAdmin={access.canAdmin} />
        {access.canAdmin && <AccessAuditLog projectID={projectID} />}
      </Stack>
    </Box>
  );
}

function useInvalidateAccess(projectID: number) {
  const queryClient = useQueryClient();
  return () => {
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}/members"] });
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}/access"] });
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}/access-audit"] });
    queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}/testers"] });
    queryClient.invalidateQueries({
      queryKey: ["get", "/v1/projects/{projectID}", { params: { path: { projectID: String(projectID) } } }],
    });
  };
}

function AddMemberForm({ projectID, members }: { projectID: number; members: ProjectMember[] }) {
  const { t } = useTranslation();
  const { data: usersData } = useUsersQuery();
  const addMutation = useAddProjectMemberMutation();
  const invalidate = useInvalidateAccess(projectID);
  const [userID, setUserID] = useState("");
  const [role, setRole] = useState<ProjectRole>("editor");

  // Only offer people who aren't members yet
  const candidates = useMemo(() => {
    const memberIDs = new Set(members.map((m) => m.user_id));
    const users = ((usersData as { users?: { id: number; displayName: string; email: string }[] })
      ?.users ?? []);
    return users.filter((u) => !memberIDs.has(u.id));
  }, [usersData, members]);

  const handleAdd = async () => {
    if (!userID) return;
    try {
      await addMutation.mutateAsync({
        params: { path: { projectID } },
        body: { user_id: Number(userID), role },
      });
      toaster.success({ title: t("members.add.success") });
      setUserID("");
      invalidate();
    } catch (err) {
      toaster.error({ title: t("members.add.error"), description: apiErrorMessage(err, "") });
    }
  };

  return (
    <Box border="sm" borderColor="border.subtle" borderRadius="lg" p={4} bg="bg.surface">
      <Text fontWeight="semibold" mb={1}>
        {t("members.add.title")}
      </Text>
      <Text fontSize="sm" color="fg.muted" mb={3}>
        {t("members.add.description")}
      </Text>
      <Flex gap={3} direction={{ base: "column", md: "row" }} align={{ md: "end" }}>
        <NativeSelect.Root size="sm" flex="2">
          <NativeSelect.Field
            aria-label={t("members.add.user")}
            value={userID}
            onChange={(e) => setUserID(e.target.value)}
          >
            <option value="">{t("members.add.user_placeholder")}</option>
            {candidates.map((u) => (
              <option key={u.id} value={String(u.id)}>
                {u.displayName} ({u.email})
              </option>
            ))}
          </NativeSelect.Field>
          <NativeSelect.Indicator />
        </NativeSelect.Root>
        <RoleSelect value={role} onChange={setRole} />
        <Button
          size="sm"
          colorPalette="brand"
          onClick={handleAdd}
          disabled={!userID}
          loading={addMutation.isPending}
        >
          {t("members.add.submit")}
        </Button>
      </Flex>
    </Box>
  );
}

function RoleSelect({
  value,
  onChange,
  disabled,
}: {
  value: ProjectRole;
  onChange: (role: ProjectRole) => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <NativeSelect.Root size="sm" flex="1" minW="32" disabled={disabled}>
      <NativeSelect.Field
        aria-label={t("members.table.role")}
        value={value}
        onChange={(e) => onChange(e.target.value as ProjectRole)}
      >
        {PROJECT_ROLES.map((r) => (
          <option key={r} value={r}>
            {t(`members.roles.${r}`)}
          </option>
        ))}
      </NativeSelect.Field>
      <NativeSelect.Indicator />
    </NativeSelect.Root>
  );
}

function MembersTable({
  projectID,
  members,
  canAdmin,
}: {
  projectID: number;
  members: ProjectMember[];
  canAdmin: boolean;
}) {
  const { t } = useTranslation();
  const { user } = useAuth();
  const navigate = useNavigate();
  const invalidate = useInvalidateAccess(projectID);
  const updateRole = useUpdateProjectMemberRoleMutation();
  const removeMember = useRemoveProjectMemberMutation();

  const handleRoleChange = async (member: ProjectMember, role: ProjectRole) => {
    try {
      await updateRole.mutateAsync({
        params: { path: { projectID, userID: member.user_id! } },
        body: { role },
      });
      toaster.success({ title: t("members.role.success") });
      invalidate();
    } catch (err) {
      toaster.error({ title: t("members.role.error"), description: apiErrorMessage(err, "") });
    }
  };

  const handleRemove = async (member: ProjectMember) => {
    const leaving = member.user_id === user?.user_id;
    try {
      await removeMember.mutateAsync({
        params: { path: { projectID, userID: member.user_id! } },
        body: {},
      });
      toaster.success({ title: leaving ? t("members.leave.success") : t("members.remove.success") });
      if (leaving) {
        // A private project disappears for someone who leaves it
        await navigate({ to: "/workspace/projects" });
        return;
      }
      invalidate();
    } catch (err) {
      toaster.error({
        title: leaving ? t("members.leave.error") : t("members.remove.error"),
        description: apiErrorMessage(err, ""),
      });
    }
  };

  return (
    <Box>
      <Text mb={3} color="fg.muted">
        {t("members.total")}: <strong>{members.length}</strong>
      </Text>
      <Table.Root size="md">
        <Table.Header>
          <Table.Row>
            <Table.ColumnHeader>{t("members.table.name")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("members.table.email")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("members.table.role")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("members.table.actions")}</Table.ColumnHeader>
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {members.map((member) => {
            const isSelf = member.user_id === user?.user_id;
            const role = (member.role ?? "viewer") as ProjectRole;
            // The owner is always an admin; ownership moves through a transfer
            const canChange = canAdmin && !member.is_owner;
            return (
              <Table.Row key={member.id}>
                <Table.Cell>
                  <HStack gap={2}>
                    <Text>{member.display_name || member.email}</Text>
                    {member.is_owner && (
                      <Badge colorPalette="purple" variant="subtle">
                        {t("members.owner")}
                      </Badge>
                    )}
                    {isSelf && (
                      <Badge variant="outline">{t("members.you")}</Badge>
                    )}
                    {member.user_deleted && (
                      <Badge colorPalette="gray">{t("members.deleted_user")}</Badge>
                    )}
                  </HStack>
                </Table.Cell>
                <Table.Cell>{member.email}</Table.Cell>
                <Table.Cell>
                  {canChange ? (
                    <RoleSelect
                      value={role}
                      onChange={(r) => handleRoleChange(member, r)}
                      disabled={updateRole.isPending}
                    />
                  ) : (
                    <Badge variant="subtle">{t(`members.roles.${role}`)}</Badge>
                  )}
                </Table.Cell>
                <Table.Cell>
                  {!member.is_owner && (canAdmin || isSelf) && (
                    <ConfirmDialog
                      trigger={
                        <Button size="xs" variant="outline" colorPalette="danger">
                          {isSelf ? t("members.leave.button") : t("members.remove.button")}
                        </Button>
                      }
                      title={isSelf ? t("members.leave.confirm_title") : t("members.remove.confirm_title")}
                      description={
                        isSelf
                          ? t("members.leave.confirm")
                          : t("members.remove.confirm", { name: member.display_name || member.email })
                      }
                      confirmLabel={isSelf ? t("members.leave.button") : t("members.remove.button")}
                      cancelLabel={t("common.cancel")}
                      onConfirm={() => handleRemove(member)}
                    />
                  )}
                </Table.Cell>
              </Table.Row>
            );
          })}
        </Table.Body>
      </Table.Root>
    </Box>
  );
}
