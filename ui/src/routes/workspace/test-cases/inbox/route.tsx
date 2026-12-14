import {
  emptyInboxFilters,
  findInboxFilterOptionsQueryOptions,
  findInboxUnseenCountQueryOptions,
  findTestCaseSummaryQueryOptions,
  inboxListInfiniteQueryOptions,
  type InboxFilters,
} from "@/data/queries/test-cases";
import { Box, Flex } from "@chakra-ui/react";
import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { createFileRoute, Outlet, useRouterState } from "@tanstack/react-router";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { SheetView } from "./sheetView";
import { InboxToolbar, type InboxView } from "@/components/inbox/InboxToolbar";
import { InboxList } from "@/components/inbox/InboxList";
import { InboxFiltersContext } from "@/lib/inbox-filters-context";

export const Route = createFileRoute("/workspace/test-cases/inbox")({
  loader: ({ context: { queryClient } }) => {
    queryClient.prefetchInfiniteQuery(inboxListInfiniteQueryOptions(emptyInboxFilters));
    queryClient.prefetchQuery(findInboxFilterOptionsQueryOptions(false));
    queryClient.prefetchQuery(findTestCaseSummaryQueryOptions());
  },
  component: TestCasePageInbox,
});

// Remember List/Grid per browser so people come back to the view they chose
const VIEW_STORAGE_KEY = "qatarina.inbox-view";
const SPLIT_WIDTH_STORAGE_KEY = "qatarina.inbox-split-width";

// Matches prior responsive sizes: md = sm (24rem / 384px), lg = md (28rem / 448px)
const LG_BREAKPOINT_PX = 1024;
const DEFAULT_MD_WIDTH = 384;
const DEFAULT_LG_WIDTH = 448;
const MIN_LEFT_WIDTH = 260;
const MIN_RIGHT_WIDTH = 360;

function readStoredView(): InboxView {
  try {
    return localStorage.getItem(VIEW_STORAGE_KEY) === "grid" ? "grid" : "list";
  } catch {
    return "list";
  }
}

function getResponsiveDefaultLeftWidth(): number {
  if (typeof window === "undefined") return DEFAULT_LG_WIDTH;
  return window.innerWidth >= LG_BREAKPOINT_PX ? DEFAULT_LG_WIDTH : DEFAULT_MD_WIDTH;
}

function readStoredLeftWidth(): number | null {
  try {
    const raw = localStorage.getItem(SPLIT_WIDTH_STORAGE_KEY);
    if (raw === null) return null;
    const parsed = Number(raw);
    return Number.isFinite(parsed) && parsed >= MIN_LEFT_WIDTH ? parsed : null;
  } catch {
    return null;
  }
}

function TestCasePageInbox() {
  // The content pane scrolls on its own, so the router's scroll reset doesn't reach it.
  // Jump back to the top whenever a different test case opens (list click, Next/Previous, after recording).
  const contentPaneRef = useRef<HTMLDivElement | null>(null);
  const splitContainerRef = useRef<HTMLDivElement | null>(null);
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  useEffect(() => {
    contentPaneRef.current?.scrollTo({ top: 0 });
  }, [pathname]);

  const [filters, setFilters] = useState<InboxFilters>(emptyInboxFilters);
  const updateFilters = useCallback(
    (changes: Partial<InboxFilters>) => setFilters((prev) => ({ ...prev, ...changes })),
    [],
  );
  const clearFilters = useCallback(() => setFilters(emptyInboxFilters), []);

  const [view, setView] = useState<InboxView>(readStoredView);
  const changeView = (next: InboxView) => {
    setView(next);
    try {
      localStorage.setItem(VIEW_STORAGE_KEY, next);
    } catch {
      // Ignore storage errors (e.g. private mode)
    }
  };

  // null means "use the default responsive width" until the user explicitly resizes
  const [customLeftWidth, setCustomLeftWidth] = useState<number | null>(readStoredLeftWidth);
  const [isDragging, setIsDragging] = useState(false);
  const [containerWidth, setContainerWidth] = useState<number | null>(null);

  // The suggest form opens in the right-hand pane, which only the list layout has
  const isGrid = view === "grid" && !pathname.endsWith("/inbox/suggest");

  useEffect(() => {
    if (isGrid) return;
    const el = splitContainerRef.current;
    if (!el) return;

    const updateWidth = () => {
      setContainerWidth(el.getBoundingClientRect().width);
    };

    updateWidth();

    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", updateWidth);
      return () => window.removeEventListener("resize", updateWidth);
    }

    const observer = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry) {
        setContainerWidth(entry.contentRect.width);
      }
    });

    observer.observe(el);
    return () => observer.disconnect();
  }, [isGrid]);

  const canFitSplit =
    containerWidth === null ||
    containerWidth === 0 ||
    containerWidth >= MIN_LEFT_WIDTH + MIN_RIGHT_WIDTH;
  const isStacked = !canFitSplit;

  const clampLeftWidth = useCallback(
    (desiredWidth: number) => {
      const measuredWidth =
        containerWidth ?? splitContainerRef.current?.getBoundingClientRect().width;
      const maxLeftWidth =
        measuredWidth && measuredWidth > 0
          ? Math.max(MIN_LEFT_WIDTH, measuredWidth - MIN_RIGHT_WIDTH)
          : 640;
      return Math.min(Math.max(desiredWidth, MIN_LEFT_WIDTH), maxLeftWidth);
    },
    [containerWidth],
  );

  const persistLeftWidth = useCallback((width: number | null) => {
    try {
      if (width === null) {
        localStorage.removeItem(SPLIT_WIDTH_STORAGE_KEY);
      } else {
        localStorage.setItem(SPLIT_WIDTH_STORAGE_KEY, String(Math.round(width)));
      }
    } catch {
      // Ignore storage errors (e.g. private mode)
    }
  }, []);

  const activeLeftWidth = clampLeftWidth(customLeftWidth ?? getResponsiveDefaultLeftWidth());

  const handleDividerPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (isStacked) return;
    if (e.button !== 0 && e.pointerType === "mouse") return;
    e.preventDefault();
    setIsDragging(true);

    const startX = e.clientX;
    const currentWidth =
      splitContainerRef.current?.querySelector<HTMLElement>("[data-inbox-left-panel]")
        ?.getBoundingClientRect().width ?? activeLeftWidth;
    let latestWidth = clampLeftWidth(currentWidth);
    setCustomLeftWidth(latestWidth);

    const prevUserSelect = document.body.style.userSelect;
    const prevCursor = document.body.style.cursor;
    document.body.style.userSelect = "none";
    document.body.style.cursor = "col-resize";

    const onPointerMove = (moveEvent: PointerEvent) => {
      const delta = moveEvent.clientX - startX;
      latestWidth = clampLeftWidth(currentWidth + delta);
      setCustomLeftWidth(latestWidth);
    };

    const onPointerUp = () => {
      setIsDragging(false);
      document.body.style.userSelect = prevUserSelect;
      document.body.style.cursor = prevCursor;
      window.removeEventListener("pointermove", onPointerMove);
      window.removeEventListener("pointerup", onPointerUp);
      persistLeftWidth(latestWidth);
    };

    window.addEventListener("pointermove", onPointerMove);
    window.addEventListener("pointerup", onPointerUp);
  };

  useEffect(() => {
    if (customLeftWidth === null) return;
    const onResize = () => {
      setCustomLeftWidth((prev) => (prev === null ? null : clampLeftWidth(prev)));
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [customLeftWidth, clampLeftWidth]);

  // Verify whether `findInboxUnseenCountQueryOptions` is a function or an object in `@/data/queries/test-cases`
  const { data: unseenCount = 0 } = useQuery(findInboxUnseenCountQueryOptions());
  const { data: filterOptions, isPlaceholderData: isStaleFilterOptions } = useQuery({
    ...findInboxFilterOptionsQueryOptions(filters.includeClosed, filters.projectId),
    // Keep the previous options showing while another project's options load
    placeholderData: keepPreviousData,
  });

  // A chosen environment, test plan or module can drop out of the options, e.g. a closed
  // test plan after switching back to open only. Clear it, otherwise the inbox stays
  // filtered by something the dropdowns no longer show. Only fresh options are used,
  // never the previous ones kept on screen while new ones load.
  useEffect(() => {
    if (!filterOptions || isStaleFilterOptions) return;
    const isListed = (options: { value?: string }[] | undefined, value: string) =>
      !value || (options ?? []).some((option) => option.value === value);
    const changes: Partial<InboxFilters> = {};
    if (!isListed(filterOptions.environments, filters.environmentId)) changes.environmentId = "";
    if (!isListed(filterOptions.test_plans, filters.testPlanId)) changes.testPlanId = "";
    if (!isListed(filterOptions.modules, filters.module)) changes.module = "";
    if (Object.keys(changes).length > 0) updateFilters(changes);
  }, [
    filterOptions,
    isStaleFilterOptions,
    filters.environmentId,
    filters.testPlanId,
    filters.module,
    updateFilters,
  ]);
  // Same query (and cache entry) as the list and grid; read here for the total in the toolbar
  const { data: listData } = useInfiniteQuery(inboxListInfiniteQueryOptions(filters));
  const totalCount = listData?.pages[0]?.pagination?.total;

  // Names for the grid view, from the projects and environments present in the inbox
  const projectMap = useMemo(() => {
    const map: Record<number, string> = {};
    filterOptions?.projects?.forEach((p) => {
      map[Number(p.value)] = p.label ?? "";
    });
    return map;
  }, [filterOptions]);
  const environmentMap = useMemo(() => {
    const map: Record<number, string> = {};
    filterOptions?.environments?.forEach((e) => {
      map[Number(e.value)] = e.label ?? "";
    });
    return map;
  }, [filterOptions]);

  const clampedMdDefault = clampLeftWidth(DEFAULT_MD_WIDTH);
  const clampedLgDefault = clampLeftWidth(DEFAULT_LG_WIDTH);

  const leftPanelWidthProp = isStacked
    ? "full"
    : customLeftWidth !== null
      ? { base: "full", md: `${activeLeftWidth}px` }
      : { base: "full", md: `${clampedMdDefault}px`, lg: `${clampedLgDefault}px` };

  const maxLeftAriaValue =
    containerWidth && containerWidth >= MIN_LEFT_WIDTH + MIN_RIGHT_WIDTH
      ? Math.round(containerWidth - MIN_RIGHT_WIDTH)
      : undefined;

  return (
    <Flex
      direction="column"
      // Fill the space under the app bar so the list and the test case scroll separately
      h={{ base: "auto", md: "calc(100dvh - 10rem)" }}
      minH="lg"
      border="sm"
      borderColor="border.subtle"
      borderRadius="lg"
      overflow="hidden"
      bg="bg.surface"
    >
      <InboxToolbar
        filters={filters}
        onFiltersChange={updateFilters}
        onClearFilters={clearFilters}
        options={filterOptions}
        view={view}
        onViewChange={changeView}
        totalCount={totalCount}
        unseenCount={unseenCount}
      />

      {isGrid ? (
        <Box flex="1" minH={0} overflow="hidden" bg="bg.canvas">
          <SheetView projectMap={projectMap} environmentMap={environmentMap} filters={filters} />
        </Box>
      ) : (
        <Flex
          ref={splitContainerRef}
          flex="1"
          minH={0}
          direction={isStacked ? "column" : { base: "column", md: "row" }}
        >
          <Box
            data-inbox-left-panel=""
            w={leftPanelWidthProp}
            minW={isStacked ? 0 : { md: `${MIN_LEFT_WIDTH}px` }}
            flexShrink={0}
            borderBottom={isStacked ? "sm" : { base: "sm", md: "none" }}
            borderColor="border.subtle"
            bg="bg.surface"
            overflowY="auto"
            maxH={isStacked ? "50vh" : { base: "50vh", md: "none" }}
          >
            <InboxList filters={filters} onClearFilters={clearFilters} />
          </Box>

          {!isStacked && (
            <Box
              display={{ base: "none", md: "flex" }}
              alignItems="center"
              justifyContent="center"
              w="6px"
              mx="-2.5px"
              zIndex={2}
              cursor="col-resize"
              role="separator"
              aria-orientation="vertical"
              aria-label="Resize inbox panels"
              aria-valuenow={Math.round(activeLeftWidth)}
              aria-valuemin={MIN_LEFT_WIDTH}
              aria-valuemax={maxLeftAriaValue}
              tabIndex={0}
              onPointerDown={handleDividerPointerDown}
              onDoubleClick={() => {
                setCustomLeftWidth(null);
                persistLeftWidth(null);
              }}
              onKeyDown={(e) => {
                if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
                  e.preventDefault();
                  const step = e.key === "ArrowLeft" ? -16 : 16;
                  const next = clampLeftWidth(activeLeftWidth + step);
                  setCustomLeftWidth(next);
                  persistLeftWidth(next);
                }
              }}
              _hover={{ "& > div": { bg: "brand.solid", w: "2px" } }}
              _focusVisible={{
                outline: "2px solid",
                outlineColor: "brand.focusRing",
                "& > div": { bg: "brand.solid" },
              }}
            >
              <Box
                h="full"
                w={isDragging ? "2px" : "1px"}
                bg={isDragging ? "brand.solid" : "border.subtle"}
                transition="background-color 0.15s, width 0.15s"
              />
            </Box>
          )}

          <Box
            ref={contentPaneRef}
            flex="1"
            minW={isStacked ? 0 : { md: `${MIN_RIGHT_WIDTH}px` }}
            p={{ base: 4, md: 6 }}
            bg="bg.canvas"
            overflowY="auto"
          >
            <InboxFiltersContext.Provider value={filters}>
              <Outlet />
            </InboxFiltersContext.Provider>
          </Box>
        </Flex>
      )}
    </Flex>
  );
}