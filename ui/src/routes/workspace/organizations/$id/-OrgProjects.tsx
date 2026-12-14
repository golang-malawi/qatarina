import { Badge, Box, Button, Flex, HStack, Icon, Table, Text } from "@chakra-ui/react";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { LuLock } from "react-icons/lu";
import { useOrgProjectsQuery } from "@/services/OrgsService";

/** The organization's projects the user can see. */
export function OrgProjects({ orgId, canCreate }: { orgId: string; canCreate: boolean }) {
  const { t } = useTranslation();
  const { data, isPending, isError } = useOrgProjectsQuery(orgId);
  const projects = data?.projects ?? [];

  return (
    <Box mt={4}>
      {canCreate && (
        <Flex justify="end" mb={3}>
          <Link to="/workspace/projects/new" search={{ orgId: Number(orgId) }}>
            <Button size="sm" colorPalette="brand" data-onboarding="org-create-project-btn">
              {t("organizations.projects.create")}
            </Button>
          </Link>
        </Flex>
      )}
      {isPending ? (
        <Text color="fg.muted">{t("access.loading")}</Text>
      ) : isError ? (
        <Text color="fg.error">{t("organizations.projects.error")}</Text>
      ) : projects.length === 0 ? (
        <Text color="fg.muted">{t("organizations.projects.empty")}</Text>
      ) : (
        <Table.Root size="md">
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader>{t("organizations.projects.name")}</Table.ColumnHeader>
              <Table.ColumnHeader>{t("organizations.projects.visibility")}</Table.ColumnHeader>
              <Table.ColumnHeader>{t("organizations.projects.status")}</Table.ColumnHeader>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {projects.map((p) => (
              <Table.Row key={p.id}>
                <Table.Cell>
                  <Link to="/projects/$projectId" params={{ projectId: String(p.id) }}>
                    {p.title}
                  </Link>
                </Table.Cell>
                <Table.Cell>
                  <Badge variant="subtle" colorPalette={p.is_public ? "green" : "orange"}>
                    <HStack gap={1} as="span">
                      {!p.is_public && (
                        <Icon
                          as={LuLock}
                          boxSize="3"
                          aria-hidden="true"
                        />
                      )}
                      <Text as="span">
                        {p.is_public ? t("access.visibility.public") : t("access.visibility.private")}
                      </Text>
                    </HStack>
                  </Badge>
                </Table.Cell>
                <Table.Cell>{p.is_active ? t("organizations.projects.active") : t("organizations.projects.archived")}</Table.Cell>
              </Table.Row>
            ))}
          </Table.Body>
        </Table.Root>
      )}
    </Box>
  );
}