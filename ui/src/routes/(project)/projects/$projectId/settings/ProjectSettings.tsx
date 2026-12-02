import { Box, Heading, Spinner, Text, Stack, Button } from "@chakra-ui/react";
import { useProjectQuery } from "@/services/ProjectService";
import { ArchiveControls } from "./ArchiveControls";
import { AutomatedTestingToggle } from "./AutomatedTestingToggle";
import { VisibilityControls } from "./VisibilityControls";
import { TransferProject } from "./TransferProject";
import { useNavigate } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { useProjectAccess } from "@/hooks/useProjectAccess";

export function ProjectSettings({ projectId }: { projectId: string }) {
  const { t } = useTranslation();
  const { data, isLoading, error } = useProjectQuery(projectId);
  const access = useProjectAccess(projectId);
  const navigate = useNavigate();

  if (isLoading || access.isLoading) return <Spinner size="xl" color="brand.solid" />;
  if (error) return <Text color="fg.error">{t("projects.settings.error_loading")}</Text>;
  if (!data) return <Text color="fg.muted">{t("projects.settings.no_project")}</Text>;

  const canUpdate = access.can("project.update");
  const canManageAccess = access.can("project.manage_access");
  const canTransfer = access.can("project.transfer");

  // Each section is shown to roles that can change it; the API refuses the rest
  if (!canUpdate && !canManageAccess && !canTransfer) {
    return (
      <Box p={6}>
        <Heading size="lg" mb={4}>{t("projects.settings.title")}</Heading>
        <Text color="fg.muted">{t("projects.settings.no_permission")}</Text>
      </Box>
    );
  }

  const isActive = data.is_active ?? true;

  const handleAddTemplate = () => {
    navigate({ to: `/projects/${projectId}/settings/TestCaseTemplate` });
  };

  return (
    <Box p={6}>
      <Heading size="lg" mb={6}>{t("projects.settings.title")}</Heading>
      <Stack gap={8} divideY="1px" borderColor="gray.200">

        {/* Visibility */}
        {canManageAccess && (
          <Box>
            <Heading size="md" mb={2}>{t("projects.settings.visibility.title")}</Heading>
            <Text mb={4} color="gray.600">
              {t("projects.settings.visibility.description")}
            </Text>
            <VisibilityControls projectId={projectId} isPublic={access.isPublic} />
          </Box>
        )}

        {canUpdate && (
          <>
            {/* Automated Testing Toggle */}
            <AutomatedTestingToggle projectId={projectId} />

            {/* Archive Project */}
            <Box pt={4}>
              <Heading size="md" mb={2}>{t("projects.settings.archive.title")}</Heading>
              <Text mb={4} color="gray.600">
                {t("projects.settings.archive.description")}
              </Text>
              <ArchiveControls projectId={projectId} isActive={isActive} />
            </Box>

            {/* Test Case Template */}
            <Box pt={4}>
              <Heading size="md" mb={2}>{t("projects.settings.template.title")}</Heading>
              <Text mb={4} color="gray.600">
                {t("projects.settings.template.description")}
              </Text>
              <Button onClick={handleAddTemplate} colorScheme="blue">
                {t("projects.settings.template.add_button")}
              </Button>
            </Box>
          </>
        )}

        {/* Move to another organization */}
        {canTransfer && (
          <Box pt={4}>
            <Heading size="md" mb={2}>{t("projects.settings.transfer.title")}</Heading>
            <Text mb={4} color="gray.600">
              {t("projects.settings.transfer.description", { name: access.orgName })}
            </Text>
            <TransferProject projectId={projectId} currentOrgId={access.orgId} />
          </Box>
        )}

      </Stack>
    </Box>
  );
}
