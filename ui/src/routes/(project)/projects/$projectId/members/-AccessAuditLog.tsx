import { useState } from "react";
import { Box, Button, Flex, Heading, Table, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import {
  ProjectAccessAuditEntry,
  useProjectAccessAuditQuery,
} from "@/services/ProjectAccessService";

const PAGE_SIZE = 20;

/** Who changed access to the project, and how. Admins only. */
export function AccessAuditLog({ projectID }: { projectID: number }) {
  const { t } = useTranslation();
  const [page, setPage] = useState(1);
  const { data, isPending, isError } = useProjectAccessAuditQuery(projectID, page, PAGE_SIZE);

  const entries = data?.entries ?? [];
  const total = data?.pagination?.total ?? 0;
  const lastPage = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <Box>
      <Heading size="md" mb={1}>
        {t("members.audit.title")}
      </Heading>
      <Text fontSize="sm" color="fg.muted" mb={3}>
        {t("members.audit.description")}
      </Text>

      {isPending ? (
        <Text color="fg.muted">{t("members.loading")}</Text>
      ) : isError ? (
        <Text color="fg.error">{t("members.audit.error")}</Text>
      ) : entries.length === 0 ? (
        <Text color="fg.muted">{t("members.audit.empty")}</Text>
      ) : (
        <>
          <Table.Root size="sm">
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeader>{t("members.audit.when")}</Table.ColumnHeader>
                <Table.ColumnHeader>{t("members.audit.who")}</Table.ColumnHeader>
                <Table.ColumnHeader>{t("members.audit.change")}</Table.ColumnHeader>
                <Table.ColumnHeader>{t("members.audit.reason")}</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {entries.map((entry) => (
                <Table.Row key={entry.id}>
                  <Table.Cell whiteSpace="nowrap">
                    {entry.created_at ? new Date(entry.created_at).toLocaleString() : ""}
                  </Table.Cell>
                  <Table.Cell>{entry.actor_name || t("members.audit.system")}</Table.Cell>
                  <Table.Cell>
                    <AuditChange entry={entry} />
                  </Table.Cell>
                  <Table.Cell color="fg.muted">{entry.reason}</Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
          {lastPage > 1 && (
            <Flex justify="end" align="center" gap={2} mt={3}>
              <Button size="xs" variant="outline" disabled={page <= 1} onClick={() => setPage(page - 1)}>
                {t("common.previous", "Previous")}
              </Button>
              <Text fontSize="sm" color="fg.muted">
                {page} / {lastPage}
              </Text>
              <Button
                size="xs"
                variant="outline"
                disabled={page >= lastPage}
                onClick={() => setPage(page + 1)}
              >
                {t("common.next", "Next")}
              </Button>
            </Flex>
          )}
        </>
      )}
    </Box>
  );
}

function AuditChange({ entry }: { entry: ProjectAccessAuditEntry }) {
  const { t } = useTranslation();
  const target = entry.target_name || t("members.deleted_user");
  const role = (value?: string) => (value ? t(`members.roles.${value}`, value) : "");
  switch (entry.action) {
    case "member_added":
      return <>{t("members.audit.member_added", { name: target, role: role(entry.new_value) })}</>;
    case "member_removed":
      return <>{t("members.audit.member_removed", { name: target })}</>;
    case "role_changed":
      return (
        <>
          {t("members.audit.role_changed", {
            name: target,
            from: role(entry.old_value),
            to: role(entry.new_value),
          })}
        </>
      );
    case "ownership_transferred":
      return <>{t("members.audit.ownership_transferred", { name: target })}</>;
    case "visibility_changed":
      return (
        <>
          {t("members.audit.visibility_changed", {
            to: t(`members.visibility.${entry.new_value}`, entry.new_value ?? ""),
          })}
        </>
      );
  }
  return <>{entry.action}</>;
}
