import { Button, Text } from "@chakra-ui/react";
import type { ReactElement, ReactNode } from "react";
import { useState } from "react";
import { AppDialog } from "@/components/ui/app-dialog";

type ConfirmDialogProps = {
  trigger: ReactElement;
  title: ReactNode;
  description?: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  confirmColorPalette?: "red" | "brand" | "green" | "orange" | "gray";
  onConfirm: () => Promise<void> | void;
  // Stops confirming, e.g. while something the action needs is not done yet
  confirmDisabled?: boolean;
  // Called each time the dialog opens, e.g. to refresh what it shows
  onOpen?: () => void;
  // Extra content shown under the description, such as a warning. A function
  // receives a callback that closes the dialog, e.g. for links inside it.
  children?: ReactNode | ((close: () => void) => ReactNode);
};

export function ConfirmDialog({
  trigger,
  title,
  description,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  confirmColorPalette = "red",
  onConfirm,
  confirmDisabled = false,
  onOpen,
  children,
}: ConfirmDialogProps) {
  const [open, setOpen] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const handleConfirm = async () => {
    try {
      setIsSubmitting(true);
      await onConfirm();
      setOpen(false);
    } catch (error) {
      console.error("Confirm dialog action failed", error);
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <AppDialog
      open={open}
      onOpenChange={(details) => {
        if (isSubmitting) return;
        setOpen(details.open);
        if (details.open) onOpen?.();
      }}
      title={title}
      trigger={trigger}
      footer={
        <>
          <Button
            variant="outline"
            onClick={() => setOpen(false)}
            disabled={isSubmitting}
          >
            {cancelLabel}
          </Button>
          <Button
            colorPalette={confirmColorPalette}
            onClick={handleConfirm}
            loading={isSubmitting}
            disabled={confirmDisabled}
          >
            {confirmLabel}
          </Button>
        </>
      }
    >
      {description ? <Text color="fg.subtle">{description}</Text> : null}
      {typeof children === "function" ? children(() => setOpen(false)) : children}
    </AppDialog>
  );
}
