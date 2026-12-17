import { Badge, type BadgeProps } from "@chakra-ui/react";
import { IconFlask } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";

// Marks a feature that is not fully built yet, e.g. automated test plan execution,
// which waits on the test runner
export function ExperimentalBadge(props: BadgeProps) {
  const { t } = useTranslation();
  return (
    <Badge colorPalette="purple" variant="subtle" size="xs" {...props}>
      <IconFlask size={12} />
      {t("common.experimental")}
    </Badge>
  );
}
