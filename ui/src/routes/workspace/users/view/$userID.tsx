import {
  Box,
  Flex,
  Heading,
  Text,
  Button,
  Stack,
  Spinner,
  Image,
} from "@chakra-ui/react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useGetUserQuery, deleteUserByID } from "@/services/UserService";
import { useAuth } from "@/hooks/isLoggedIn";
import ErrorAlert from "@/components/ui/error-alert";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { toaster } from "@/components/ui/toaster";
import { useTranslation } from "react-i18next";
import { useState } from "react";
import { useUserOwnedProjectsQuery } from "@/services/ProjectAccessService";
import { OwnedProjectsDecisions } from "@/components/users/OwnedProjectsDecisions";
import { OwnedProjectDecision, ownedProjectsReady } from "@/components/users/owned-projects";

export const Route = createFileRoute("/workspace/users/view/$userID")({
  component: ViewUserProfile,
});

function ViewUserProfile() {
  const { t } = useTranslation();
  const { userID } = Route.useParams();
  const navigate = useNavigate();
  const { user: loggedInUser } = useAuth();

  const { data: user, isPending, isError, error } = useGetUserQuery(userID);
  const { data: loggedInUserProfile } = useGetUserQuery(
    loggedInUser?.user_id?.toString() || ""
  );

  const isOwnProfile = loggedInUser?.user_id === Number(userID);
  const canEditUser = isOwnProfile || loggedInUserProfile?.is_super_admin === true;
  const canDeactivate = isOwnProfile || loggedInUserProfile?.is_super_admin === true;

  // Projects the user owns must be handed over or settled first
  const { data: ownedData, refetch: refetchOwned } = useUserOwnedProjectsQuery(Number(userID), {
    enabled: canDeactivate && Number(userID) > 0,
  });
  const ownedProjects = ownedData?.projects ?? [];
  const [decisions, setDecisions] = useState<Record<number, OwnedProjectDecision>>({});
  const deletionReady = ownedProjectsReady(ownedProjects, isOwnProfile, decisions);

  const handleDeactivate = async () => {
    try {
      // openapi-fetch does not throw on 4xx/5xx; it returns { error } instead.
      const { error: deactivateError } = await deleteUserByID(userID, {
        projects: Object.values(decisions),
      });
      if (deactivateError) {
        toaster.error({
          title: t("users.view.deactivate_failed"),
          description:
            (deactivateError as { detail?: string })?.detail ||
            t("common.unknown_error"),
        });
        return;
      }

      toaster.success({ title: t("users.view.deactivate_success") });

      if (isOwnProfile) {
        // The account is gone; end this session instead of leaving it usable.
        await navigate({ to: "/logout", replace: true });
        return;
      }
      await navigate({ to: "/workspace/users" });
    } catch (err) {
      toaster.error({
        title: t("users.view.deactivate_failed"),
        description: (err as Error)?.message || t("common.unknown_error"),
      });
    }
  };

  if (isPending) {
    return (
      <Flex justify="center" align="center" p={6}>
        <Spinner size="lg" color="brand.solid" />
      </Flex>
    );
  }

  if (isError || !user) {
    return (
      <ErrorAlert
        message={`${t("users.view.error")}: ${
          (error as Error)?.message || t("common.unknown_error")
        }`}
      />
    );
  }

  const displayName = user.display_name ?? t("common.not_available");
  const email = user.email ?? t("common.not_available");
  const role = user.is_super_admin ? t("users.view.super_admin") : t("users.view.user");
  const joinedAt = user.created_at
    ? new Date(user.created_at).toLocaleDateString()
    : t("common.unknown");

  const avatarUrl = `https://api.dicebear.com/7.x/initials/svg?seed=${encodeURIComponent(
    displayName
  )}`;

  return (
    <Box p={6}>
      <Heading size="lg" mb={4} color="fg.heading">
        {t("users.view.title")}: {displayName}
      </Heading>

      <Flex
        direction="column"
        align="center"
        p={6}
        border="sm"
        borderColor="border.subtle"
        borderRadius="xl"
        maxW="md"
        mx="auto"
        shadow="card"
        bg="bg.surface"
      >
        <Image
          src={avatarUrl}
          alt={displayName}
          borderRadius="full"
          boxSize="24"
          mb="4"
        />

        <Heading size="md" color="fg.heading">
          {displayName}
        </Heading>
        <Text color="fg.muted">{email}</Text>
        <Text color="fg.subtle" mt={1}>
          {t("users.view.role")}: {role}
        </Text>
        <Text fontSize="sm" color="fg.subtle" mt={2}>
          {t("users.view.joined_on")}: {joinedAt}
        </Text>

        <Box my={4} w="100%" borderTop="sm" borderColor="border.muted" />

        <Stack direction="row" gap={3}>
          {canEditUser && (
            <Button
              colorPalette="brand"
              onClick={() =>
                navigate({ to: "/workspace/users/$userID/edit", params: { userID } })
              }
            >
              {t("users.view.edit_button")}
            </Button>
          )}
          {canDeactivate && (
            <ConfirmDialog
              trigger={
                <Button colorPalette="danger" variant="outline">
                  {t("users.view.deactivate_button")}
                </Button>
              }
              title={t("users.view.deactivate_confirm_title")}
              description={t("users.view.deactivate_confirm")}
              confirmLabel={t("users.view.deactivate_button")}
              cancelLabel={t("common.cancel")}
              onConfirm={handleDeactivate}
              onOpen={() => {
                setDecisions({});
                refetchOwned();
              }}
              confirmDisabled={!deletionReady}
            >
              <OwnedProjectsDecisions
                projects={ownedProjects}
                selfDeletion={isOwnProfile}
                decisions={decisions}
                onChange={setDecisions}
              />
            </ConfirmDialog>
          )}
        </Stack>
      </Flex>
    </Box>
  );
}
