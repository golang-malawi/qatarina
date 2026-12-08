import { useState } from "react";
import { Button, Flex, NativeSelect, Text } from "@chakra-ui/react";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import { useOrgsQuery } from "@/services/OrgsService";
import { apiErrorMessage, useTransferProjectMutation } from "@/services/ProjectAccessService";

/**
 * Moves the project to another of the user's organizations. The new
 * organization's roles apply from then on, so collaborators are removed.
 */
export function TransferProject({ projectId, currentOrgId }: { projectId: string; currentOrgId?: number }) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const { data } = useOrgsQuery();
  const mutation = useTransferProjectMutation();
  const [orgId, setOrgId] = useState("");

  const orgs = (data?.orgs ?? []).filter((o) => o.id !== currentOrgId);
  const target = orgs.find((o) => String(o.id) === orgId);

  const handleTransfer = async () => {
    try {
      await mutation.mutateAsync({
        params: { path: { projectID: Number(projectId) } },
        body: { org_id: Number(orgId) },
      });
      for (const path of ["/v1/projects/{projectID}/access", "/v1/projects/{projectID}", "/v1/projects", "/v1/orgs"]) {
        queryClient.invalidateQueries({ queryKey: ["get", path] });
      }
      toaster.success({ title: t("projects.settings.transfer.success", { name: target?.name ?? "" }) });
      setOrgId("");
    } catch (err) {
      toaster.error({ title: t("projects.settings.transfer.error"), description: apiErrorMessage(err, "") });
    }
  };

  if (orgs.length === 0) {
    return <Text color="fg.muted">{t("projects.settings.transfer.no_orgs")}</Text>;
  }

  return (
    <Flex gap={3} direction={{ base: "column", md: "row" }} align={{ md: "center" }}>
      <NativeSelect.Root size="sm" maxW="sm">
        <NativeSelect.Field
          aria-label={t("projects.settings.transfer.target")}
          value={orgId}
          onChange={(e) => setOrgId(e.target.value)}
        >
          <option value="">{t("projects.settings.transfer.choose")}</option>
          {orgs.map((o) => (
            <option key={o.id} value={String(o.id)}>
              {o.is_personal ? t("organizations.personal_name", { name: o.name }) : o.name}
            </option>
          ))}
        </NativeSelect.Field>
        <NativeSelect.Indicator />
      </NativeSelect.Root>
      <ConfirmDialog
        trigger={
          <Button size="sm" colorPalette="danger" variant="outline" disabled={!target}>
            {t("projects.settings.transfer.button")}
          </Button>
        }
        title={t("projects.settings.transfer.confirm_title")}
        description={t("projects.settings.transfer.confirm", { name: target?.name ?? "" })}
        confirmLabel={t("projects.settings.transfer.button")}
        cancelLabel={t("common.cancel")}
        onConfirm={handleTransfer}
        confirmDisabled={!target}
      />
    </Flex>
  );
}
