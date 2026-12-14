import { Breadcrumb as ChakraBreadcrumb } from "@chakra-ui/react";
import { Link, useLocation, useRouter } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import {
  findTestCaseByIdQueryOptions,
  findTestCaseInboxByIdQueryOptions,
} from "@/data/queries/test-cases";
import { useAuth } from "@/hooks/isLoggedIn";

interface BreadcrumbItem {
  label: string;
  href?: string;
}

interface BreadcrumbProps {
  items?: BreadcrumbItem[];
}

function formatTestCaseBreadcrumbLabel(
  code?: string,
  title?: string,
): string {
  const trimmedCode = code?.trim();
  const trimmedTitle = title?.trim();
  const truncatedTitle = truncateBreadcrumbTitle(trimmedTitle);

  if (trimmedCode && truncatedTitle) {
    return `${trimmedCode} - ${truncatedTitle}`;
  }
  return truncatedTitle || trimmedCode || "";
}

function truncateBreadcrumbTitle(
  title?: string,
  maxLength = 40,
): string {
  if (!title) return "";

  const trimmedTitle = title.trim();
  if (trimmedTitle.length <= maxLength) return trimmedTitle;

  const shortened = trimmedTitle.slice(0, maxLength).trimEnd();
  const lastSpace = shortened.lastIndexOf(" ");
  const wordSafeTitle =
    lastSpace >= maxLength / 2 ? shortened.slice(0, lastSpace) : shortened;

  return `${wordSafeTitle}...`;
}

export function Breadcrumb({ items }: BreadcrumbProps) {
  const location = useLocation();
  const router = useRouter();
  const { user } = useAuth();

  const pathname = location.pathname;
  const inboxMatch = pathname.match(
    /^\/workspace\/test-cases\/inbox\/([^/]+)(?:\/|$)/,
  );
  const projectMatch = pathname.match(
    /^\/projects\/[^/]+\/test-cases\/([^/]+)(?:\/|$)/,
  );
  const testCaseId = inboxMatch?.[1] || projectMatch?.[1];
  const isInboxTestCase = Boolean(inboxMatch);
  const currentUserId = user?.user_id;
  const accountCacheKey = currentUserId?.toString() ?? "anonymous";

  const inboxTestCaseQuery = findTestCaseInboxByIdQueryOptions(
    testCaseId ?? "",
    undefined,
  );
  const { data: inboxTestCase } = useQuery({
    ...inboxTestCaseQuery,
    queryKey: [
      ...inboxTestCaseQuery.queryKey,
      "account",
      accountCacheKey,
    ],
    enabled: Boolean(testCaseId && isInboxTestCase && currentUserId),
  });
  const projectTestCaseQuery = findTestCaseByIdQueryOptions(testCaseId ?? "");
  const { data: projectTestCase } = useQuery({
    ...projectTestCaseQuery,
    queryKey: [
      ...projectTestCaseQuery.queryKey,
      "account",
      accountCacheKey,
    ],
    enabled: Boolean(testCaseId && !isInboxTestCase && currentUserId),
  });
  const testCase = isInboxTestCase ? inboxTestCase : projectTestCase;
  const testCaseLabel = testCase
    ? formatTestCaseBreadcrumbLabel(testCase.code, testCase.title)
    : undefined;

  // If items not provided, generate from pathname
  const breadcrumbItems = items || (() => {
    const pathSegments = pathname.split("/").filter(Boolean);
    const result: BreadcrumbItem[] = [];
    let currentPath = "";

    if (pathSegments[0] === "projects") {
      result.push({ label: "Projects", href: "/workspace/projects" });
      currentPath = "/projects";
      pathSegments.shift();
    }

    pathSegments.forEach((segment, index) => {
      currentPath += `/${segment}`;
      const label =
        testCaseId && segment === testCaseId && testCaseLabel
          ? testCaseLabel
          : segment
              .split("-")
              .map(word => word.charAt(0).toUpperCase() + word.slice(1))
              .join(" ");

      const href =
        currentPath === "/workspace"
          ? "/workspace/dashboard"
          : getMatchingRouteHref(currentPath, router);

      result.push({
        label,
        href: index === pathSegments.length - 1 ? undefined : href,
      });
    });

    return result.filter(
      (item, index) => item.href || index === result.length - 1,
    );
  })();

  if (breadcrumbItems.length === 0) {
    return null;
  }

  return (
    <ChakraBreadcrumb.Root>
      <ChakraBreadcrumb.List>
        {breadcrumbItems.map((item, index) => (
          <ChakraBreadcrumb.Item key={index}>
            {index > 0 && <ChakraBreadcrumb.Separator />}
            {item.href ? (
              <ChakraBreadcrumb.Link asChild>
                <Link to={item.href}>{item.label}</Link>
              </ChakraBreadcrumb.Link>
            ) : (
              <ChakraBreadcrumb.CurrentLink>{item.label}</ChakraBreadcrumb.CurrentLink>
            )}
          </ChakraBreadcrumb.Item>
        ))}
      </ChakraBreadcrumb.List>
    </ChakraBreadcrumb.Root>
  );
}

function getMatchingRouteHref(
  path: string,
  router: ReturnType<typeof useRouter>,
): string | undefined {
  const matches = router.matchRoutes(path);
  const lastMatch = matches[matches.length - 1];
  const normalizePath = (value: string) => value.replace(/\/+$/, "") || "/";

  return lastMatch && normalizePath(lastMatch.pathname) === normalizePath(path)
    ? path
    : undefined;
}

