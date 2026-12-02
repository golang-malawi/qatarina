import { useState } from "react";
import { Badge, Box, Button, Field, Flex, Heading, HStack, Input, SimpleGrid, Stack, Text, Wrap } from "@chakra-ui/react";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { AppDialog } from "@/components/ui/app-dialog";
import { Checkbox } from "@/components/ui/checkbox";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import { useOrgAccess } from "@/hooks/useOrgAccess";
import {
  OrgRole,
  useCreateOrgRoleMutation,
  useDeleteOrgRoleMutation,
  useOrgRolesQuery,
  useUpdateOrgRoleMutation,
} from "@/services/OrgsService";
import { apiErrorMessage, usePermissionsQuery, type Permission, type PermissionInfo } from "@/services/ProjectAccessService";

/**
 * The organization's roles. Each is a set of permissions; the predefined ones
 * can be customized (except the owner's) and new ones added.
 */
export function OrgRoles({ orgId }: { orgId: string }) {
  const { t } = useTranslation();
  const access = useOrgAccess(orgId);
  const { data, isPending, isError } = useOrgRolesQuery(orgId);
  const { data: permsData } = usePermissionsQuery();
  const roles = data?.roles ?? [];
  const catalog = permsData?.permissions ?? [];
  const canManage = access.can("org.manage_roles");
  const [editing, setEditing] = useState<OrgRole | "new" | null>(null);

  return (
    <Box mt={4}>
      <Flex justify="space-between" align="center" mb={3} gap={3} wrap="wrap">
        <Text color="fg.muted" fontSize="sm">
          {t("organizations.roles.description")}
        </Text>
        {canManage && (
          <Button size="sm" colorPalette="brand" onClick={() => setEditing("new")}>
            {t("organizations.roles.create")}
          </Button>
        )}
      </Flex>
      {isPending ? (
        <Text color="fg.muted">{t("access.loading")}</Text>
      ) : isError ? (
        <Text color="fg.error">{t("organizations.roles.error")}</Text>
      ) : (
        <Stack gap={3}>
          {roles.map((role) => (
            <RoleCard
              key={role.id}
              orgId={orgId}
              role={role}
              catalog={catalog}
              canManage={canManage}
              onEdit={() => setEditing(role)}
            />
          ))}
        </Stack>
      )}
      {editing && (
        <RoleEditor
          orgId={orgId}
          role={editing === "new" ? undefined : editing}
          catalog={catalog}
          grantable={(p) => access.can(p)}
          onClose={() => setEditing(null)}
        />
      )}
    </Box>
  );
}

function RoleCard({
  orgId,
  role,
  catalog,
  canManage,
  onEdit,
}: {
  orgId: string;
  role: OrgRole;
  catalog: PermissionInfo[];
  canManage: boolean;
  onEdit: () => void;
}) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const deleteMutation = useDeleteOrgRoleMutation();
  const assigned = role.member_count + role.collaborator_count;

  const handleDelete = async () => {
    try {
      await deleteMutation.mutateAsync({ params: { path: { orgID: Number(orgId), roleID: role.id } } });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/orgs/{orgID}/roles"] });
      toaster.success({ title: t("organizations.roles.deleted", { name: role.name }) });
    } catch (err) {
      toaster.error({ title: t("organizations.roles.delete_error"), description: apiErrorMessage(err, "") });
    }
  };

  return (
    <Box border="sm" borderColor="border.subtle" borderRadius="lg" p={4} bg="bg.surface">
      <Flex justify="space-between" align="start" gap={3} wrap="wrap">
        <Box>
          <HStack gap={2}>
            <Heading size="sm">{role.name}</Heading>
            {role.is_predefined && <Badge variant="subtle">{t("organizations.roles.predefined")}</Badge>}
          </HStack>
          {role.description && (
            <Text fontSize="sm" color="fg.muted">
              {role.description}
            </Text>
          )}
          <Text fontSize="xs" color="fg.subtle" mt={1}>
            {t("organizations.roles.assigned", { members: role.member_count, collaborators: role.collaborator_count })}
          </Text>
        </Box>
        {canManage && !role.is_owner && (
          <HStack gap={2}>
            <Button size="xs" variant="outline" onClick={onEdit}>
              {t("organizations.roles.edit")}
            </Button>
            {!role.is_predefined && (
              <ConfirmDialog
                trigger={
                  <Button size="xs" variant="outline" colorPalette="danger" disabled={assigned > 0}>
                    {t("organizations.roles.delete")}
                  </Button>
                }
                title={t("organizations.roles.delete_title", { name: role.name })}
                description={t("organizations.roles.delete_confirm")}
                confirmLabel={t("organizations.roles.delete")}
                cancelLabel={t("common.cancel")}
                onConfirm={handleDelete}
              />
            )}
          </HStack>
        )}
      </Flex>
      <Wrap gap={1} mt={3}>
        {role.is_owner ? (
          <Badge colorPalette="purple">{t("organizations.roles.all_permissions")}</Badge>
        ) : role.permissions.length === 0 ? (
          <Text fontSize="sm" color="fg.muted">
            {t("organizations.roles.no_permissions")}
          </Text>
        ) : (
          role.permissions.map((p) => (
            <Badge key={p} variant="outline" title={catalog.find((c) => c.key === p)?.description}>
              {p}
            </Badge>
          ))
        )}
      </Wrap>
    </Box>
  );
}

/** Groups permissions by what they act on: org, project, test_case, ... */
function groupPermissions(catalog: PermissionInfo[]) {
  const groups = new Map<string, PermissionInfo[]>();
  for (const p of catalog) {
    const group = p.key.split(".")[0];
    groups.set(group, [...(groups.get(group) ?? []), p]);
  }
  return [...groups];
}

function RoleEditor({
  orgId,
  role,
  catalog,
  grantable,
  onClose,
}: {
  orgId: string;
  role?: OrgRole;
  catalog: PermissionInfo[];
  grantable: (p: Permission) => boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const createMutation = useCreateOrgRoleMutation();
  const updateMutation = useUpdateOrgRoleMutation();
  const [name, setName] = useState(role?.name ?? "");
  const [description, setDescription] = useState(role?.description ?? "");
  const [selected, setSelected] = useState<Set<string>>(new Set(role?.permissions ?? ["project.view"]));
  const saving = createMutation.isPending || updateMutation.isPending;

  const toggle = (key: string, on: boolean) => {
    const next = new Set(selected);
    if (on) next.add(key);
    else next.delete(key);
    setSelected(next);
  };

  const handleSave = async () => {
    const body = { name: name.trim(), description: description.trim(), permissions: [...selected] };
    try {
      if (role) {
        await updateMutation.mutateAsync({ params: { path: { orgID: Number(orgId), roleID: role.id } }, body });
      } else {
        await createMutation.mutateAsync({ params: { path: { orgID: Number(orgId) } }, body });
      }
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/orgs/{orgID}/roles"] });
      toaster.success({ title: t("organizations.roles.saved", { name: body.name }) });
      onClose();
    } catch (err) {
      toaster.error({ title: t("organizations.roles.save_error"), description: apiErrorMessage(err, "") });
    }
  };

  return (
    <AppDialog
      open
      onOpenChange={(d) => !d.open && onClose()}
      title={role ? t("organizations.roles.edit_title", { name: role.name }) : t("organizations.roles.create")}
      showCloseTrigger
      footer={
        <HStack>
          <Button variant="outline" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button colorPalette="brand" onClick={handleSave} loading={saving} disabled={!name.trim()}>
            {t("organizations.roles.save")}
          </Button>
        </HStack>
      }
    >
      <Stack gap={4}>
        <Field.Root required>
          <Field.Label>{t("organizations.roles.name")}</Field.Label>
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={60} />
        </Field.Root>
        <Field.Root>
          <Field.Label>{t("organizations.roles.description_label")}</Field.Label>
          <Input value={description} onChange={(e) => setDescription(e.target.value)} maxLength={500} />
        </Field.Root>
        <Text fontSize="sm" color="fg.muted">
          {t("organizations.roles.grant_hint")}
        </Text>
        {groupPermissions(catalog).map(([group, perms]) => (
          <Box key={group}>
            <Text fontWeight="semibold" fontSize="sm" mb={1}>
              {t(`organizations.roles.group.${group}`, group)}
            </Text>
            <SimpleGrid columns={{ base: 1, md: 2 }} gap={1}>
              {perms.map((p) => (
                <Checkbox
                  key={p.key}
                  checked={selected.has(p.key)}
                  disabled={!grantable(p.key as Permission)}
                  onCheckedChange={(e) => toggle(p.key, !!e.checked)}
                >
                  <Text fontSize="sm">{p.description}</Text>
                </Checkbox>
              ))}
            </SimpleGrid>
          </Box>
        ))}
      </Stack>
    </AppDialog>
  );
}
