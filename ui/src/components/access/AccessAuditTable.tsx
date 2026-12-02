import { Box, Button, Flex, Heading, Table, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import type { AccessAuditEntry } from "@/services/ProjectAccessService";

type AccessAuditTableProps = {
  entries: AccessAuditEntry[];
  total: number;
  page: number;
  pageSize: number;
  onPageChange: (page: number) => void;
  isPending: boolean;
  isError: boolean;
};

/** Who changed access, and how. Shared by organizations and projects. */
export function AccessAuditTable({
  entries,
  total,
  page,
  pageSize,
  onPageChange,
  isPending,
  isError,
}: AccessAuditTableProps) {
  const { t } = useTranslation();
  const lastPage = Math.max(1, Math.ceil(total / pageSize));

  return (
    <Box>
      <Heading size="md" mb={1}>
        {t("access.audit.title")}
      </Heading>
      <Text fontSize="sm" color="fg.muted" mb={3}>
        {t("access.audit.description")}
      </Text>
      {isPending ? (
        <Text color="fg.muted">{t("access.loading")}</Text>
      ) : isError ? (
        <Text color="fg.error">{t("access.audit.error")}</Text>
      ) : entries.length === 0 ? (
        <Text color="fg.muted">{t("access.audit.empty")}</Text>
      ) : (
        <>
          <Table.Root size="sm">
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeader>{t("access.audit.when")}</Table.ColumnHeader>
                <Table.ColumnHeader>{t("access.audit.who")}</Table.ColumnHeader>
                <Table.ColumnHeader>{t("access.audit.change")}</Table.ColumnHeader>
                <Table.ColumnHeader>{t("access.audit.reason")}</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {entries.map((entry) => (
                <Table.Row key={entry.id}>
                  <Table.Cell whiteSpace="nowrap">
                    {entry.created_at ? new Date(entry.created_at).toLocaleString() : ""}
                  </Table.Cell>
                  <Table.Cell>{entry.actor_name || t("access.audit.system")}</Table.Cell>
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
              <Button size="xs" variant="outline" disabled={page <= 1} onClick={() => onPageChange(page - 1)}>
                {t("common.previous", "Previous")}
              </Button>
              <Text fontSize="sm" color="fg.muted">
                {page} / {lastPage}
              </Text>
              <Button
                size="xs"
                variant="outline"
                disabled={page >= lastPage}
                onClick={() => onPageChange(page + 1)}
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

function AuditChange({ entry }: { entry: AccessAuditEntry }) {
  const { t } = useTranslation();
  const name = entry.target_name || t("access.deleted_user");
  const values = { name, from: entry.old_value ?? "", to: entry.new_value ?? "" };
  switch (entry.action) {
    case "member_added":
      return <>{t("access.audit.member_added", values)}</>;
    case "member_removed":
      return <>{t("access.audit.member_removed", values)}</>;
    case "role_changed":
      return <>{t("access.audit.role_changed", values)}</>;
    case "collaborator_added":
      return <>{t("access.audit.collaborator_added", values)}</>;
    case "collaborator_removed":
      return <>{t("access.audit.collaborator_removed", values)}</>;
    case "collaborator_role_changed":
      return <>{t("access.audit.collaborator_role_changed", values)}</>;
    case "visibility_changed":
      return <>{t("access.audit.visibility_changed", values)}</>;
    case "project_transferred":
      return <>{t("access.audit.project_transferred", values)}</>;
    case "role_created":
      return <>{t("access.audit.role_created", values)}</>;
    case "role_updated":
      return <>{t("access.audit.role_updated", values)}</>;
    case "role_deleted":
      return <>{t("access.audit.role_deleted", values)}</>;
  }
  return <>{entry.action}</>;
}
