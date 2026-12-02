import { Box, NativeSelect, Stack, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import type { AccountDeletionCheck } from "@/services/ProjectAccessService";
import type { DeletionDecisions } from "./owned-projects";

/**
 * What happens to the projects and organizations a user owns when their
 * account is deleted. Deleting your own account: projects with collaborators
 * and teams with other members must be handed over first; projects where you
 * are alone are kept (inactive) or deleted. A super admin deleting someone
 * else picks a new owner for each team with members, and looks after the
 * rest themselves.
 */
export function OwnedProjectsDecisions({
  check,
  selfDeletion,
  decisions,
  onChange,
}: {
  check: AccountDeletionCheck | undefined;
  selfDeletion: boolean;
  decisions: DeletionDecisions;
  onChange: (decisions: DeletionDecisions) => void;
}) {
  const { t } = useTranslation();
  const projects = check?.personal_projects ?? [];
  const orgs = check?.orgs ?? [];
  if (projects.length === 0 && orgs.length === 0) return null;

  return (
    <Stack gap={3} mt={3}>
      {orgs.length > 0 && <Text fontWeight="semibold">{t("users.delete_check.orgs_title")}</Text>}
      {orgs.map((o) => (
        <Box key={o.org_id} border="sm" borderColor="border.subtle" borderRadius="md" p={3}>
          <Text fontWeight="medium" mb={2}>
            {o.name}
          </Text>
          {o.other_member_count === 0 ? (
            <Text fontSize="sm" color="fg.muted">
              {selfDeletion ? t("users.delete_check.org_alone") : t("users.delete_check.you_become_owner")}
            </Text>
          ) : selfDeletion ? (
            <Text fontSize="sm" color="fg.error">
              {t("users.delete_check.org_make_owner_first")}
            </Text>
          ) : (
            <NativeSelect.Root size="sm">
              <NativeSelect.Field
                aria-label={o.name}
                value={decisions.newOwners[o.org_id] ? String(decisions.newOwners[o.org_id]) : ""}
                onChange={(e) =>
                  onChange({ ...decisions, newOwners: { ...decisions.newOwners, [o.org_id]: Number(e.target.value) } })
                }
              >
                <option value="">{t("users.delete_check.choose_owner")}</option>
                {o.candidate_new_owners.map((m) => (
                  <option key={m.user_id} value={String(m.user_id)}>
                    {m.display_name || m.email} ({m.role_name})
                  </option>
                ))}
              </NativeSelect.Field>
              <NativeSelect.Indicator />
            </NativeSelect.Root>
          )}
        </Box>
      ))}

      {projects.length > 0 && <Text fontWeight="semibold">{t("users.delete_check.projects_title")}</Text>}
      {projects.map((p) => (
        <Box key={p.project_id} border="sm" borderColor="border.subtle" borderRadius="md" p={3}>
          <Text fontWeight="medium" mb={2}>
            {p.title}
          </Text>
          {!selfDeletion ? (
            <Text fontSize="sm" color="fg.muted">
              {t("users.delete_check.project_kept")}
            </Text>
          ) : p.collaborator_count > 0 ? (
            <Text fontSize="sm" color="fg.error">
              {t("users.delete_check.project_move_first")}
            </Text>
          ) : (
            <NativeSelect.Root size="sm">
              <NativeSelect.Field
                aria-label={p.title}
                value={decisions.deleteProjects[p.project_id] ? "delete" : "keep"}
                onChange={(e) =>
                  onChange({
                    ...decisions,
                    deleteProjects: { ...decisions.deleteProjects, [p.project_id]: e.target.value === "delete" },
                  })
                }
              >
                <option value="keep">{t("users.delete_check.keep")}</option>
                <option value="delete">{t("users.delete_check.delete")}</option>
              </NativeSelect.Field>
              <NativeSelect.Indicator />
            </NativeSelect.Root>
          )}
        </Box>
      ))}
    </Stack>
  );
}
