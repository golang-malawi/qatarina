import { useEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";
import {
  Box,
  Button,
  Dialog,
  Flex,
  HStack,
  Icon,
  Input,
  Portal,
  Text,
} from "@chakra-ui/react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import type { IconType } from "react-icons";
import {
  FiArrowRight,
  FiClipboard,
  FiFolderPlus,
  FiInbox,
  FiList,
  FiMoon,
  FiSun,
} from "react-icons/fi";
import type { NavItem } from "@/lib/navigation";
import { THEME_OPTIONS, useColorMode } from "@/components/ui/color-mode";

interface Command {
  title: string;
  description: string;
  keywords?: string;
  icon: IconType;
  run: () => void;
}

interface CommandPaletteProps {
  items: NavItem[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function flattenNavigation(items: NavItem[]): NavItem[] {
  return items.flatMap((item) => [item, ...flattenNavigation(item.children ?? [])]);
}

export function CommandPalette({
  items,
  open,
  onOpenChange,
}: CommandPaletteProps) {
  const navigate = useNavigate();
  const location = useLocation();
  const { colorMode, setColorMode, toggleColorMode } = useColorMode();
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const commandListRef = useRef<HTMLDivElement>(null);
  const projectId = location.pathname.match(/^\/projects\/([^/]+)/)?.[1];

  const commands = useMemo<Command[]>(() => {
    const navigationCommands = flattenNavigation(items).map((item) => ({
      title: item.name,
      description: `Go to ${item.name}`,
      keywords: item.path,
      icon: item.icon,
      run: () => navigate({ to: item.path }),
    }));

    return [
      ...navigationCommands,
      {
        title: "Open Inbox",
        description: "Go to your assigned test cases",
        keywords: "unseen assigned",
        icon: FiInbox,
        run: () => navigate({ to: "/workspace/test-cases/inbox" }),
      },
      {
        title: "Workspace Dashboard",
        description: "Open the workspace home",
        keywords: "home",
        icon: FiArrowRight,
        run: () => navigate({ to: "/workspace/dashboard" }),
      },
      {
        title: "Create Project",
        description: "Start a new project",
        keywords: "new",
        icon: FiFolderPlus,
        run: () => navigate({ to: "/workspace/projects/new" }),
      },
      ...(projectId
        ? [
            {
              title: "Create Test Case",
              description: "Add a test case to this project",
              keywords: "new",
              icon: FiClipboard,
              run: () =>
                navigate({ to: `/projects/${projectId}/test-cases/new` }),
            },
            {
              title: "Create Test Plan",
              description: "Create a test plan for this project",
              keywords: "new",
              icon: FiList,
              run: () =>
                navigate({ to: `/projects/${projectId}/test-plans/new` }),
            },
          ]
        : []),
      {
        title: "Toggle Color Theme",
        description: `Current theme: ${colorMode}`,
        keywords: "appearance light dark system",
        icon: colorMode === "dark" ? FiMoon : FiSun,
        run: toggleColorMode,
      },
      ...THEME_OPTIONS.map((theme) => ({
        title: `Use ${theme.label} Theme`,
        description:
          theme.value === colorMode ? "Currently selected" : "Change the app theme",
        keywords: "appearance color",
        icon: theme.icon,
        run: () => setColorMode(theme.value),
      })),
    ];
  }, [colorMode, items, navigate, projectId, setColorMode, toggleColorMode]);

  const filteredCommands = useMemo(() => {
    const normalizedQuery = query.trim().toLowerCase();
    if (!normalizedQuery) return commands;
    return commands.filter((command) =>
      `${command.title} ${command.description} ${command.keywords ?? ""}`
        .toLowerCase()
        .includes(normalizedQuery),
    );
  }, [commands, query]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  useEffect(() => {
    if (!open) return;
    commandListRef.current
      ?.querySelector<HTMLElement>('[aria-selected="true"]')
      ?.scrollIntoView({ block: "nearest" });
  }, [activeIndex, filteredCommands, open]);

  useEffect(() => {
    const handleShortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        if (open) setQuery("");
        onOpenChange(!open);
      }
    };

    window.addEventListener("keydown", handleShortcut);
    return () => window.removeEventListener("keydown", handleShortcut);
  }, [onOpenChange, open]);

  const selectCommand = (command: Command) => {
    flushSync(() => {
      setQuery("");
      onOpenChange(false);
    });
    command.run();
  };

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) setQuery("");
    onOpenChange(nextOpen);
  };

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(details) => handleOpenChange(details.open)}
      size="lg"
      placement="center"
    >
      <Portal>
        <Dialog.Backdrop />
        <Dialog.Positioner>
          <Dialog.Content
            bg="bg.surface"
            border="sm"
            borderColor="border.subtle"
            maxW="xl"
            overflow="hidden"
          >
            <Dialog.Header pb="3">
              <Dialog.Title>Command palette</Dialog.Title>
            </Dialog.Header>
            <Dialog.Body pt="0" px="4">
              <Input
                autoFocus
                aria-label="Search commands"
                placeholder="Search commands..."
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                onKeyDown={(event) => {

                  if (event.nativeEvent && event.nativeEvent.isComposing) return;

                  if (event.key === "ArrowDown") {
                    event.preventDefault();
                    setActiveIndex((index) =>
                      Math.max(
                        0,
                        Math.min(index + 1, filteredCommands.length - 1),
                      ),
                    );
                  } else if (event.key === "ArrowUp") {
                    event.preventDefault();
                    setActiveIndex((index) => Math.max(index - 1, 0));
                  } else if (event.key === "Enter" && filteredCommands[activeIndex]) {
                    event.preventDefault();
                    selectCommand(filteredCommands[activeIndex]);
                  }
                }}
              />
              <Box
                ref={commandListRef}
                role="listbox"
                aria-label="Commands"
                maxH="min(60vh, 480px)"
                overflowY="auto"
                mt="3"
                pb="2"
              >
                {filteredCommands.map((command, index) => (
                  <Button
                    key={`${command.title}-${index}`}
                    role="option"
                    aria-selected={index === activeIndex}
                    variant="ghost"
                    justifyContent="flex-start"
                    w="full"
                    h="auto"
                    minH="12"
                    px="3"
                    py="2"
                    mb="1"
                    bg={index === activeIndex ? "bg.subtle" : "transparent"}
                    onMouseEnter={() => setActiveIndex(index)}
                    onClick={() => selectCommand(command)}
                  >
                    <HStack w="full" gap="3" textAlign="left">
                      <Icon as={command.icon} color="fg.muted" boxSize="4" />
                      <Flex direction="column" flex="1" minW="0" align="start">
                        <Text fontSize="sm" fontWeight="medium" color="fg.heading">
                          {command.title}
                        </Text>
                        <Text fontSize="xs" color="fg.muted">
                          {command.description}
                        </Text>
                      </Flex>
                      {index === activeIndex && (
                        <Text fontSize="xs" color="fg.subtle">
                          Enter
                        </Text>
                      )}
                    </HStack>
                  </Button>
                ))}
                {filteredCommands.length === 0 && (
                  <Text py="8" textAlign="center" fontSize="sm" color="fg.muted">
                    No commands found.
                  </Text>
                )}
              </Box>
            </Dialog.Body>
            <Dialog.Footer pt="2">
              <Text fontSize="xs" color="fg.subtle">
                Use ↑ ↓ to navigate · Enter to select · Esc to close
              </Text>
            </Dialog.Footer>
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog.Root>
  );
}
