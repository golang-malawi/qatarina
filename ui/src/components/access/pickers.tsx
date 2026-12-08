import { useEffect, useState } from "react";
import { Box, Input, NativeSelect, Stack, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import $api from "@/lib/api/query";
import type { OrgRole } from "@/services/OrgsService";

/** Picks one of an organization's roles. */
export function RoleSelect({
  roles,
  value,
  onChange,
  disabled,
  placeholder,
  width = "40",
}: {
  roles: OrgRole[];
  value: number | "";
  onChange: (roleId: number) => void;
  disabled?: boolean;
  placeholder?: string;
  width?: string;
}) {
  const { t } = useTranslation();
  return (
    <NativeSelect.Root size="sm" w={{ base: "full", md: width }} flexShrink={0} disabled={disabled}>
      <NativeSelect.Field
        aria-label={t("access.role")}
        value={value === "" ? "" : String(value)}
        onChange={(e) => e.target.value && onChange(Number(e.target.value))}
      >
        {placeholder !== undefined && <option value="">{placeholder}</option>}
        {roles.map((r) => (
          <option key={r.id} value={String(r.id)}>
            {r.name}
          </option>
        ))}
      </NativeSelect.Field>
      <NativeSelect.Indicator />
    </NativeSelect.Root>
  );
}

type FoundUser = { id: number; displayName: string; email: string };

function useDebounced(value: string, ms: number) {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => setDebounced(value), ms);
    return () => clearTimeout(id);
  }, [value, ms]);
  return debounced;
}

/**
 * Finds a user by name or email, searching the server as the person types,
 * and leaving out the ones already present. Clearing value resets it.
 */
export function UserSearch({
  value,
  onChange,
  excludeIds,
}: {
  value: string;
  onChange: (userId: string) => void;
  excludeIds: Iterable<number | undefined>;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState("");
  const [open, setOpen] = useState(false);
  const keyword = useDebounced(text.trim(), 250);
  const { data, isFetching } = $api.useQuery(
    "get",
    "/v1/users/query",
    { params: { query: { keyword } } },
    { enabled: open && keyword.length >= 2 },
  );

  // The parent clears the value after adding someone
  useEffect(() => {
    if (value === "") setText("");
  }, [value]);

  const excluded = new Set(excludeIds);
  const results = ((data?.users ?? []) as FoundUser[]).filter((u) => !excluded.has(u.id));

  const pick = (u: FoundUser) => {
    onChange(String(u.id));
    setText(u.displayName ? `${u.displayName} (${u.email})` : u.email);
    setOpen(false);
  };

  return (
    <Box position="relative" flex="1" minW={0}>
      <Input
        size="sm"
        aria-label={t("access.user")}
        placeholder={t("access.search_user")}
        value={text}
        onChange={(e) => {
          setText(e.target.value);
          setOpen(true);
          if (value) onChange("");
        }}
        onFocus={() => setOpen(true)}
        onBlur={() => setTimeout(() => setOpen(false), 150)}
      />
      {open && keyword.length >= 2 && (
        <Stack
          position="absolute"
          top="100%"
          left={0}
          right={0}
          mt={1}
          zIndex="dropdown"
          bg="bg.surface"
          border="sm"
          borderColor="border.subtle"
          borderRadius="md"
          shadow="md"
          gap={0}
          maxH="64"
          overflowY="auto"
        >
          {isFetching && results.length === 0 ? (
            <Text px={3} py={2} fontSize="sm" color="fg.muted">
              {t("access.loading")}
            </Text>
          ) : results.length === 0 ? (
            <Text px={3} py={2} fontSize="sm" color="fg.muted">
              {t("access.no_users_found")}
            </Text>
          ) : (
            results.map((u) => (
              <Box
                key={u.id}
                role="option"
                cursor="pointer"
                px={3}
                py={2}
                _hover={{ bg: "bg.muted" }}
                onMouseDown={(e: React.MouseEvent) => e.preventDefault()}
                onClick={() => pick(u)}
              >
                <Text fontSize="sm">{u.displayName || u.email}</Text>
                <Text fontSize="xs" color="fg.muted">
                  {u.email}
                </Text>
              </Box>
            ))
          )}
        </Stack>
      )}
    </Box>
  );
}
