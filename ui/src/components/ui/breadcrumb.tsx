import { Breadcrumb as ChakraBreadcrumb } from "@chakra-ui/react";
import { Link, useLocation, useRouter } from "@tanstack/react-router";

interface BreadcrumbItem {
  label: string;
  href?: string;
}

interface BreadcrumbProps {
  items?: BreadcrumbItem[];
}

export function Breadcrumb({ items }: BreadcrumbProps) {
  const location = useLocation();
  const router = useRouter();
  
  // If items not provided, generate from pathname
  const breadcrumbItems = items || (() => {
    const pathSegments = location.pathname.split("/").filter(Boolean);
    const result: BreadcrumbItem[] = [];
    let currentPath = "";

    if (pathSegments[0] === "projects") {
      result.push({ label: "Projects", href: "/workspace/projects" });
      currentPath = "/projects";
      pathSegments.shift();
    }

    pathSegments.forEach((segment, index) => {
      currentPath += `/${segment}`;
      const label = segment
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

