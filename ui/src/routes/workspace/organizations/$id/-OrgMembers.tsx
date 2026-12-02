import { useState } from "react";
import { Badge, Box, Button, Flex, HStack, Table, Text } from "@chakra-ui/react";
import { useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import { RoleSelect, UserSelect } from "@/components/access/pickers";
import { useAuth } from "@/hooks/isLoggedIn";
import { useOrgAccess } from "@/hooks/useOrgAccess";
import {
  OrgMember,
  OrgRole,
  useAddOrgMemberMutation,
  useOrgMembersQuery,
  useOrgRolesQuery,
  useRemoveOrgMemberMutation,
  useUpdateOrgMemberRoleMutation,
} from "@/services/OrgsService";
import { apiErrorMessage } from "@/services/ProjectAccessService";

function useInvalidateOrg() {
  const queryClient = useQueryClient();
  return () => {
    for (const path of [
      "/v1/orgs",
      "/v1/orgs/{orgID}",
      "/v1/orgs/{orgID}/members",
      "/v1/orgs/{orgID}/roles",
      "/v1/orgs/{orgID}/access",
      "/v1/orgs/{orgID}/access-audit",
    ]) {
      queryClient.invalidateQueries({ queryKey: ["get", path] });
    }
  };
}

/**
 * The organization's members and their roles. A member's role applies to every
 * project of the organization.
 */
export function OrgMembers({ orgId, isPersonal }: { orgId: string; isPersonal: boolean }) {
  const { t } = useTranslation();
  const access = useOrgAccess(orgId);
  const { data, isPending, isError } = useOrgMembersQuery(orgId);
  const { data: rolesData } = useOrgRolesQuery(orgId);
  const members = data?.members ?? [];
  // Only owners can make owners, so the owner role is offered to them alone
  const roles = (rolesData?.roles ?? []).filter((r) => !r.is_owner || access.isOwner || access.isSuperAdmin);
  const canManage = access.can("org.manage_members");

  return (
    <Box mt={4}>
      {isPersonal ? (
        <Text fontSize="sm" color="fg.muted" mb={4}>
          {t("organizations.members.personal")}
        </Text>
      ) : (
        canManage && <AddMember orgId={orgId} roles={roles} members={members} />
      )}
      {isPending ? (
        <Text color="fg.muted">{t("access.loading")}</Text>
      ) : isError ? (
        <Text color="fg.error">{t("organizations.members.error")}</Text>
      ) : (
        <MembersTable orgId={orgId} members={members} roles={roles} canManage={canManage && !isPersonal} isPersonal={isPersonal} />
      )}
    </Box>
  );
}

function AddMember({ orgId, roles, members }: { orgId: string; roles: OrgRole[]; members: OrgMember[] }) {
  const { t } = useTranslation();
  const addMutation = useAddOrgMemberMutation();
  const invalidate = useInvalidateOrg();
  const [userId, setUserId] = useState("");
  const [roleId, setRoleId] = useState<number | "">("");
  const chosenRole = roleId === "" ? roles.find((r) => r.key === "editor")?.id ?? "" : roleId;

  const handleAdd = async () => {
    if (!userId || chosenRole === "") return;
    try {
      await addMutation.mutateAsync({
        params: { path: { orgID: Number(orgId) } },
        body: { user_id: Number(userId), role_id: chosenRole },
      });
      toaster.success({ title: t("organizations.members.added") });
      setUserId("");
      invalidate();
    } catch (err) {
      toaster.error({ title: t("organizations.members.add_error"), description: apiErrorMessage(err, "") });
    }
  };

  return (
    <Box border="sm" borderColor="border.subtle" borderRadius="lg" p={4} bg="bg.surface" mb={4}>
      <Text fontWeight="semibold" mb={3}>
        {t("organizations.members.add_title")}
      </Text>
      <Flex gap={3} direction={{ base: "column", md: "row" }}>
        <UserSelect value={userId} onChange={setUserId} excludeIds={members.map((m) => m.user_id)} />
        <RoleSelect roles={roles} value={chosenRole} onChange={setRoleId} />
        <Button size="sm" colorPalette="brand" onClick={handleAdd} disabled={!userId} loading={addMutation.isPending}>
          {t("organizations.members.add_button")}
        </Button>
      </Flex>
    </Box>
  );
}

function MembersTable({
  orgId,
  members,
  roles,
  canManage,
  isPersonal,
}: {
  orgId: string;
  members: OrgMember[];
  roles: OrgRole[];
  canManage: boolean;
  isPersonal: boolean;
}) {
  const { t } = useTranslation();
  const { user } = useAuth();
  const navigate = useNavigate();
  const invalidate = useInvalidateOrg();
  const updateRole = useUpdateOrgMemberRoleMutation();
  const removeMutation = useRemoveOrgMemberMutation();

  const handleRoleChange = async (m: OrgMember, roleId: number) => {
    try {
      await updateRole.mutateAsync({ params: { path: { orgID: Number(orgId), userID: m.user_id } }, body: { role_id: roleId } });
      toaster.success({ title: t("access.role_changed") });
      invalidate();
    } catch (err) {
      toaster.error({ title: t("access.role_change_error"), description: apiErrorMessage(err, "") });
    }
  };

  const handleRemove = async (m: OrgMember) => {
    const leaving = m.user_id === user?.user_id;
    try {
      await removeMutation.mutateAsync({ params: { path: { orgID: Number(orgId), userID: m.user_id } }, body: {} });
      toaster.success({ title: leaving ? t("organizations.members.left") : t("organizations.members.removed") });
      if (leaving) {
        await navigate({ to: "/workspace/organizations" });
        return;
      }
      invalidate();
    } catch (err) {
      toaster.error({ title: t("organizations.members.remove_error"), description: apiErrorMessage(err, "") });
    }
  };

  return (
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
        {members.map((m) => {
          const isSelf = m.user_id === user?.user_id;
          // Owners can only be changed by owners, which the role list reflects
          const canChange = canManage && (!m.is_owner || roles.some((r) => r.is_owner));
          return (
            <Table.Row key={m.id}>
              <Table.Cell>
                <HStack gap={2}>
                  <Text>{m.display_name || m.email}</Text>
                  {isSelf && <Badge variant="outline">{t("access.you")}</Badge>}
                  {m.user_deleted && <Badge colorPalette="gray">{t("access.deleted_user")}</Badge>}
                </HStack>
              </Table.Cell>
              <Table.Cell>{m.email}</Table.Cell>
              <Table.Cell>
                {canChange ? (
                  <RoleSelect roles={roles} value={m.role_id} onChange={(r) => handleRoleChange(m, r)} disabled={updateRole.isPending} />
                ) : (
                  <Badge variant="subtle" colorPalette={m.is_owner ? "purple" : undefined}>
                    {m.role_name}
                  </Badge>
                )}
              </Table.Cell>
              <Table.Cell>
                {!isPersonal && (canChange || isSelf) && (
                  <ConfirmDialog
                    trigger={
                      <Button size="xs" variant="outline" colorPalette="danger">
                        {isSelf ? t("organizations.members.leave") : t("access.remove")}
                      </Button>
                    }
                    title={isSelf ? t("organizations.members.leave") : t("organizations.members.remove_title")}
                    description={
                      isSelf
                        ? t("organizations.members.leave_confirm")
                        : t("organizations.members.remove_confirm", { name: m.display_name || m.email })
                    }
                    confirmLabel={isSelf ? t("organizations.members.leave") : t("access.remove")}
                    cancelLabel={t("common.cancel")}
                    onConfirm={() => handleRemove(m)}
                  />
                )}
              </Table.Cell>
            </Table.Row>
          );
        })}
      </Table.Body>
    </Table.Root>
  );
}
