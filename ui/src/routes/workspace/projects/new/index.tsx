import { createFileRoute } from "@tanstack/react-router";
import { Box, Heading } from "@chakra-ui/react";
import { useNavigate } from "@tanstack/react-router";
import { useCreateProjectMutation } from "@/services/ProjectService";
import { toaster } from "@/components/ui/toaster";
import { DynamicForm } from "@/components/form/DynamicForm";
import { projectCreationSchema } from "@/data/forms/project-schemas";
import { projectCreationFields } from "@/data/forms/project-field-configs";
import { useTranslation } from "react-i18next";
import type { FieldConfig } from "@/components/form";
import { useOrgsQuery } from "@/services/OrgsService";
import { apiErrorMessage } from "@/services/ProjectAccessService";

export const Route = createFileRoute("/workspace/projects/new/")({
  // ?orgId=<id> starts the form in that organization
  validateSearch: (search: Record<string, unknown>): { orgId?: number } => {
    const orgId = Number(search.orgId);
    return Number.isFinite(orgId) && orgId > 0 ? { orgId } : {};
  },
  component: CreateProject,
});

function CreateProject() {
  const { t } = useTranslation();
  const createProjectMutation = useCreateProjectMutation();
  const redirect = useNavigate();
  const { orgId } = Route.useSearch();
  const { data: orgsData, isPending: orgsPending } = useOrgsQuery();
  const orgs = orgsData?.orgs ?? [];
  // The personal organization comes first; projects go there unless another is chosen
  const defaultOrg = String(orgId ?? orgs[0]?.id ?? "");
  const fields: FieldConfig[] = [
    {
      name: "org_id",
      label: t("projects.create_org.label"),
      type: "select",
      helperText: t("projects.create_org.help"),
      options: orgs.map((o) => ({
        value: String(o.id),
        label: o.is_personal ? t("organizations.personal_name", { name: o.name }) : o.name ?? "",
      })),
    },
    ...projectCreationFields,
  ];

  const handleSubmit = async (values: {
    name: string;
    description: string;
    code?: string;
    version: string;
    website_url?: string;
    visibility?: "public" | "private";
    org_id?: string;
    environments?: { name: string; description?: string; base_url?: string }[];
  }) => {
    try {
      const res = await createProjectMutation.mutateAsync({
        body: {
          name: values.name,
          description: values.description,
          code: values.code!,
          version: values.version,
          website_url: values.website_url || "",
          is_public: values.visibility !== "private",
          org_id: values.org_id ? Number(values.org_id) : undefined,
          environments: values.environments || [],
        },
      });

      if (res) {
        toaster.create({
          title: t("projects.create.success"),
          description: t("projects.create.description"),
          type: "success",
          duration: 9000,
        });
        redirect({ to: "/workspace/projects" });
      }
    } catch (err) {
      toaster.create({
        title: t("projects.create.error"),
        description: apiErrorMessage(err, t("projects.create.error_description")),
        type: "error",
        duration: 3000,
      });
    }
  };

  return (
    <Box>
      <Heading size="3xl">{t("projects.create_new")}</Heading>

      {orgsPending ? null : (
      <DynamicForm
        key={defaultOrg}
        schema={projectCreationSchema}
        fields={fields}
        defaultValues={{ org_id: defaultOrg, visibility: "public" } as never}
        onSubmit={handleSubmit}
        submitText={t("projects.create")}
        layout="vertical"
        spacing={4}
      />
      )}
    </Box>
  );
}
