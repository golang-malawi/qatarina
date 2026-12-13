import { createFileRoute, Link } from "@tanstack/react-router";
import { Badge, Box, Button, Flex, Heading, HStack, Table, Text } from "@chakra-ui/react";
import $api from "@/lib/api/query";
import { useTranslation } from "react-i18next";
import { useAuth } from "@/hooks/isLoggedIn";

export const Route = createFileRoute("/workspace/organizations/")({
  loader: ({ context: { queryClient } }) =>
    queryClient.ensureQueryData($api.queryOptions("get", "/v1/orgs")),
  component: OrgsPage,
});

/**
 * The organizations the user belongs to. Everyone has a personal one for
 * their own projects; teams are created here and share projects through roles.
 */
function OrgsPage() {
  const { t } = useTranslation();
  const auth = useAuth();
  const currentUserId = auth.user?.user_id;
  const { data: { orgs = [] } = {} } = $api.useQuery("get", "/v1/orgs");

  return (
    <Box p={6}>
      <Flex justify="space-between" align="center" mb={4}>
        <Heading size="lg" color="fg.heading">
          {t("organizations.title")}
        </Heading>
        <Link to="/workspace/organizations/new">
          <Button colorPalette="brand">{t("organizations.create_button")}</Button>
        </Link>
      </Flex>
      <Table.Root>
        <Table.Header>
          <Table.Row>
            <Table.ColumnHeader>{t("organizations.column.name")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.your_role")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.members")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.projects")}</Table.ColumnHeader>
            <Table.ColumnHeader>{t("organizations.column.actions")}</Table.ColumnHeader>
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {orgs.map((org) => {
            // A personal org is only "Personal" to the user who owns it. Anyone
            // else who was added to it is just a member.
            const isOwnPersonal =
              org.is_personal && Number(org.created_by) === Number(currentUserId);
            const isMemberOfOthersPersonal = org.is_personal && !isOwnPersonal;

            return (
              <Table.Row key={org.id}>
                <Table.Cell>
                  <HStack gap={2}>
                    <Text>{org.name}</Text>
                    {isOwnPersonal && (
                      <Badge colorPalette="purple" variant="subtle">
                        {t("organizations.personal")}
                      </Badge>
                    )}
                    {isMemberOfOthersPersonal && org.role_name && (
                      <Badge colorPalette="gray" variant="subtle">
                        {t("organizations.member")}
                      </Badge>
                    )}
                  </HStack>
                </Table.Cell>
                <Table.Cell>{org.role_name || t("common.not_available")}</Table.Cell>
                <Table.Cell>{org.member_count}</Table.Cell>
                <Table.Cell>{org.project_count}</Table.Cell>
                <Table.Cell>
                  <Link to="/workspace/organizations/$id" params={{ id: String(org.id) }}>
                    <Button size="sm" colorPalette="brand" variant="outline">
                      {t("organizations.view")}
                    </Button>
                  </Link>
                </Table.Cell>
              </Table.Row>
            );
          })}
        </Table.Body>
      </Table.Root>
    </Box>
  );
}