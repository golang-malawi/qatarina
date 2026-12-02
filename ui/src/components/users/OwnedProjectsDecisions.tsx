import { Box, NativeSelect, Stack, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import type { OwnedProjectDecision } from "./owned-projects";
import type { OwnedProject } from "@/services/ProjectAccessService";


/**
 * What happens to the projects a user owns when their account is deleted.
 * Deleting your own account: projects with other members must be transferred
 * first, and projects where you are the only member are kept (inactive) or
 * deleted. A super admin deleting someone else picks a new owner from each
 * project's admins, or becomes the owner when there is none.
 */
export function OwnedProjectsDecisions({
  projects,
  selfDeletion,
  decisions,
  onChange,
}: {
  projects: OwnedProject[];
  selfDeletion: boolean;
  decisions: Record<number, OwnedProjectDecision>;
  onChange: (decisions: Record<number, OwnedProjectDecision>) => void;
}) {
  const { t } = useTranslation();
  if (projects.length === 0) return null;

  const set = (projectID: number, decision: Partial<OwnedProjectDecision>) =>
    onChange({ ...decisions, [projectID]: { project_id: projectID, ...decision } });

  return (
    <Stack gap={3} mt={3}>
      <Text fontWeight="semibold">{t("users.delete_projects.title")}</Text>
      {projects.map((p) => {
        const projectID = p.project_id!;
        const candidates = p.candidate_new_owners ?? [];
        const shared = (p.other_member_count ?? 0) > 0;
        return (
          <Box key={projectID} border="sm" borderColor="border.subtle" borderRadius="md" p={3}>
            <Text fontWeight="medium" mb={2}>
              {p.title}
            </Text>
            {selfDeletion ? (
              shared ? (
                <Text fontSize="sm" color="fg.error">
                  {t("users.delete_projects.transfer_first")}
                </Text>
              ) : (
                <NativeSelect.Root size="sm">
                  <NativeSelect.Field
                    aria-label={p.title}
                    value={decisions[projectID]?.delete_project ? "delete" : "keep"}
                    onChange={(e) => set(projectID, { delete_project: e.target.value === "delete" })}
                  >
                    <option value="keep">{t("users.delete_projects.keep")}</option>
                    <option value="delete">{t("users.delete_projects.delete")}</option>
                  </NativeSelect.Field>
                  <NativeSelect.Indicator />
                </NativeSelect.Root>
              )
            ) : candidates.length > 0 ? (
              <NativeSelect.Root size="sm">
                <NativeSelect.Field
                  aria-label={p.title}
                  value={decisions[projectID]?.new_owner_id ? String(decisions[projectID].new_owner_id) : ""}
                  onChange={(e) => set(projectID, { new_owner_id: Number(e.target.value) || undefined })}
                >
                  <option value="">{t("users.delete_projects.choose_owner")}</option>
                  {candidates.map((m) => (
                    <option key={m.user_id} value={String(m.user_id)}>
                      {m.display_name || m.email}
                    </option>
                  ))}
                </NativeSelect.Field>
                <NativeSelect.Indicator />
              </NativeSelect.Root>
            ) : (
              <Text fontSize="sm" color="fg.muted">
                {t("users.delete_projects.you_become_owner")}
              </Text>
            )}
          </Box>
        );
      })}
    </Stack>
  );
}

