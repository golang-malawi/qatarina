import { useState } from "react";
import { Button, Flex, NativeSelect, Text } from "@chakra-ui/react";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import {
  apiErrorMessage,
  useProjectMembersQuery,
  useTransferProjectOwnershipMutation,
} from "@/services/ProjectAccessService";

/**
 * Hand the project to another admin. Only the owner or a super admin sees
 * this; the previous owner stays an admin.
 */
export function OwnershipTransfer({ projectId }: { projectId: string }) {
  const { t } = useTranslation();
  const projectID = Number(projectId);
  const queryClient = useQueryClient();
  const { data } = useProjectMembersQuery(projectID);
  const mutation = useTransferProjectOwnershipMutation();
  const [newOwnerID, setNewOwnerID] = useState("");

  const admins = (data?.members ?? []).filter((m) => m.role === "admin" && !m.is_owner && !m.user_deleted);
  const newOwner = admins.find((m) => String(m.user_id) === newOwnerID);

  const handleTransfer = async () => {
    try {
      await mutation.mutateAsync({
        params: { path: { projectID } },
        body: { new_owner_id: Number(newOwnerID) },
      });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}/access"] });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}/members"] });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}"] });
      toaster.success({ title: t("projects.settings.ownership.success") });
      setNewOwnerID("");
    } catch (err) {
      toaster.error({
        title: t("projects.settings.ownership.error"),
        description: apiErrorMessage(err, ""),
      });
    }
  };

  if (admins.length === 0) {
    return <Text color="fg.muted">{t("projects.settings.ownership.no_admins")}</Text>;
  }

  return (
    <Flex gap={3} direction={{ base: "column", md: "row" }} align={{ md: "center" }}>
      <NativeSelect.Root size="sm" maxW="sm">
        <NativeSelect.Field
          aria-label={t("projects.settings.ownership.new_owner")}
          value={newOwnerID}
          onChange={(e) => setNewOwnerID(e.target.value)}
        >
          <option value="">{t("projects.settings.ownership.choose")}</option>
          {admins.map((m) => (
            <option key={m.user_id} value={String(m.user_id)}>
              {m.display_name || m.email}
            </option>
          ))}
        </NativeSelect.Field>
        <NativeSelect.Indicator />
      </NativeSelect.Root>
      <ConfirmDialog
        trigger={
          <Button size="sm" colorPalette="danger" variant="outline" disabled={!newOwner}>
            {t("projects.settings.ownership.button")}
          </Button>
        }
        title={t("projects.settings.ownership.confirm_title")}
        description={t("projects.settings.ownership.confirm", {
          name: newOwner?.display_name || newOwner?.email || "",
        })}
        confirmLabel={t("projects.settings.ownership.button")}
        cancelLabel={t("common.cancel")}
        onConfirm={handleTransfer}
        confirmDisabled={!newOwner}
      />
    </Flex>
  );
}
