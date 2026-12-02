import { useMemo } from "react";
import { NativeSelect } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import { useUsersQuery } from "@/services/UserService";
import type { OrgRole } from "@/services/OrgsService";

/** Picks one of an organization's roles. */
export function RoleSelect({
  roles,
  value,
  onChange,
  disabled,
  placeholder,
}: {
  roles: OrgRole[];
  value: number | "";
  onChange: (roleId: number) => void;
  disabled?: boolean;
  placeholder?: string;
}) {
  const { t } = useTranslation();
  return (
    <NativeSelect.Root size="sm" minW="36" disabled={disabled}>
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

type UserOption = { id: number; displayName: string; email: string };

/** Picks a user, leaving out the ones already present. */
export function UserSelect({
  value,
  onChange,
  excludeIds,
}: {
  value: string;
  onChange: (userId: string) => void;
  excludeIds: Iterable<number | undefined>;
}) {
  const { t } = useTranslation();
  const { data } = useUsersQuery();
  const options = useMemo(() => {
    const excluded = new Set(excludeIds);
    const users = (data as { users?: UserOption[] } | undefined)?.users ?? [];
    return users.filter((u) => !excluded.has(u.id));
  }, [data, excludeIds]);

  return (
    <NativeSelect.Root size="sm" flex="2">
      <NativeSelect.Field aria-label={t("access.user")} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">{t("access.choose_user")}</option>
        {options.map((u) => (
          <option key={u.id} value={String(u.id)}>
            {u.displayName} ({u.email})
          </option>
        ))}
      </NativeSelect.Field>
      <NativeSelect.Indicator />
    </NativeSelect.Root>
  );
}
