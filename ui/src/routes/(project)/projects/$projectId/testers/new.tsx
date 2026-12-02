import { Box, Heading, Spinner, Text } from "@chakra-ui/react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useAssignTestersMutation } from "@/services/TesterService";
import { useProjectCollaboratorsQuery } from "@/services/ProjectAccessService";
import { useOrgMembersQuery } from "@/services/OrgsService";
import { useProjectAccess } from "@/hooks/useProjectAccess";
import { DynamicForm, FieldConfig } from "@/components/form";
import { toaster } from "@/components/ui/toaster";
import { useState } from "react";
import { z } from "zod";
import { useTranslation } from "react-i18next";

export const Route = createFileRoute(
  "/(project)/projects/$projectId/testers/new"
)({
  component: AddTesterPage,
});

function AddTesterPage() {
  const { t } = useTranslation();
  const { projectId } = Route.useParams();
  const projectID = Number(projectId);
  const assignMutation = useAssignTestersMutation();
  const navigate = useNavigate();
  const [submitting, setSubmitting] = useState(false);

  // Only people with access to the project can be testers: members of its
  // organization and its collaborators
  const access = useProjectAccess(projectId);
  const orgMembers = useOrgMembersQuery(access.orgId ?? 0, { enabled: !!access.orgId && !!access.orgRole });
  const collaborators = useProjectCollaboratorsQuery(projectID);

  if (access.isLoading || collaborators.isPending) return <Spinner size="lg" color="brand.solid" />;
  if (collaborators.isError) return <Text color="fg.error">{t("testers.error.load_users")}</Text>;

  const people = new Map<number, string>();
  for (const m of orgMembers.data?.members ?? []) {
    people.set(m.user_id, `${m.display_name || m.email} (${m.role_name})`);
  }
  for (const c of collaborators.data?.collaborators ?? []) {
    if (!people.has(c.user_id)) people.set(c.user_id, `${c.display_name || c.email} (${c.role_name})`);
  }
  const userOptions = [...people].map(([id, label]) => ({ label, value: String(id) }));

  const schema = z.object({
    user_id: z.coerce.number(),
    role: z.enum([
      t("testers.roles.lead"),
      t("testers.roles.dev_member"),
      t("testers.roles.qa"),
      t("testers.roles.admin"),
      t("testers.roles.guest"),
      t("testers.roles.user"),
    ]),
  });

  const fields: FieldConfig[] = [
    { name: "user_id", label: t("testers.new.user"), type: "select", options: userOptions },
    {
      name: "role",
      label: t("testers.new.role"),
      type: "select",
      options: [
        { label: t("testers.roles.lead"), value: "Lead Tester" },
        { label: t("testers.roles.dev_member"), value: "Dev Team Member" },
        { label: t("testers.roles.qa"), value: "QA Engineer" },
        { label: t("testers.roles.admin"), value: "Admin" },
        { label: t("testers.roles.guest"), value: "Guest Tester" },
        { label: t("testers.roles.user"), value: "User" },
      ],
    },
  ];

  const handleSubmit = async (values: { user_id: number; role: string }) => {
    setSubmitting(true);
    try {
      await assignMutation.mutateAsync({
        params: { path: { projectID } },
        body: {
          project_id: projectID,
          testers: [
            {
              user_id: Number(values.user_id),
              role: values.role,
            },
          ],
        },
      });
      toaster.create({
        title: t("testers.new.success"),
        description: t("testers.new.success_description"),
        type: "success",
      });
      navigate({ to: "/projects/$projectId/testers", params: { projectId } });
    } catch {
      toaster.create({
        title: t("testers.new.error"),
        description: t("testers.new.error_description"),
        type: "error",
      });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Box p={6}>
      <Heading size="lg" mb={4} color="fg.heading">
        {t("testers.new.title")}
      </Heading>
      <Text mb={4} color="fg.muted">
        {t("testers.new.members_only")}
      </Text>
      <DynamicForm
        schema={schema}
        fields={fields}
        onSubmit={handleSubmit}
        submitText={t("testers.new.submit")}
        submitLoading={submitting}
        layout="vertical"
        spacing={4}
      />
    </Box>
  );
}
