import { useState } from "react";
import { Button, HStack, RadioGroup, Stack, Text } from "@chakra-ui/react";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toaster } from "@/components/ui/toaster";
import {
  apiErrorMessage,
  useUpdateProjectVisibilityMutation,
} from "@/services/ProjectAccessService";

/** Make the project public (anyone signed in can view it) or private (members only). */
export function VisibilityControls({ projectId, isPublic }: { projectId: string; isPublic: boolean }) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const mutation = useUpdateProjectVisibilityMutation();
  const [value, setValue] = useState(isPublic ? "public" : "private");

  const handleSave = async () => {
    try {
      await mutation.mutateAsync({
        params: { path: { projectID: Number(projectId) } },
        body: { is_public: value === "public" },
      });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}/access"] });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects/{projectID}"] });
      queryClient.invalidateQueries({ queryKey: ["get", "/v1/projects"] });
      toaster.success({ title: t("projects.settings.visibility.success") });
    } catch (err) {
      toaster.error({
        title: t("projects.settings.visibility.error"),
        description: apiErrorMessage(err, ""),
      });
    }
  };

  return (
    <Stack gap={4}>
      <RadioGroup.Root value={value} onValueChange={(e) => e.value && setValue(e.value)}>
        <Stack gap={3}>
          <RadioGroup.Item value="public">
            <RadioGroup.ItemHiddenInput />
            <RadioGroup.ItemIndicator />
            <Stack gap={0}>
              <RadioGroup.ItemText>{t("members.visibility.public")}</RadioGroup.ItemText>
              <Text fontSize="sm" color="fg.muted">
                {t("projects.settings.visibility.public_help")}
              </Text>
            </Stack>
          </RadioGroup.Item>
          <RadioGroup.Item value="private">
            <RadioGroup.ItemHiddenInput />
            <RadioGroup.ItemIndicator />
            <Stack gap={0}>
              <RadioGroup.ItemText>{t("members.visibility.private")}</RadioGroup.ItemText>
              <Text fontSize="sm" color="fg.muted">
                {t("projects.settings.visibility.private_help")}
              </Text>
            </Stack>
          </RadioGroup.Item>
        </Stack>
      </RadioGroup.Root>
      <HStack>
        <Button
          colorPalette="brand"
          onClick={handleSave}
          loading={mutation.isPending}
          disabled={(value === "public") === isPublic}
        >
          {t("projects.settings.visibility.save")}
        </Button>
      </HStack>
    </Stack>
  );
}
