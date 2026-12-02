# Access control

Who can see and change what in qatarina. Agreed in discussion
[#464](https://github.com/golang-malawi/qatarina/discussions/464).

## The model

- **Organizations own projects.** Every project belongs to exactly one
  organization.
- **Everyone has a personal organization.** It is created automatically and
  is where their projects go unless they choose another organization. It
  works exactly like any other organization: its owner can add members and
  give them roles. The only difference is that it can't be deleted. Teams can
  also create organizations of their own.
- **Members have one role in an organization.** Their role applies to every
  project of the organization.
- **Collaborators have a role on one project.** For people outside the
  organization, such as a client, who should see one project and nothing else.
  Their role is one of the project's organization's roles.
- **Roles are sets of permissions.** Every organization starts with the
  predefined roles below. It can change their permissions (except the owner's)
  and add its own roles.
- **Super admins** (`users.is_super_admin`) are system users: they can do
  everything, everywhere, without being members.

When someone is both a member and a collaborator, they get the permissions of
both roles.

## Visibility

A project is public or private.

- **Public:** anyone signed in can view it and everything in it. Changing
  anything still needs a role that allows it.
- **Private:** only people whose role grants `project.view` (members and
  collaborators, with any predefined role) can see it. For everyone else it
  doesn't exist: it is left out of lists, search, the dashboard and the inbox,
  and naming it answers *not found*, never *forbidden*.

## Permissions

The permissions are fixed in code ([`internal/services/permissions.go`](../internal/services/permissions.go))
and in the `permissions` table, which a test keeps in step.

| Permission | Allows |
|---|---|
| `org.update` | Editing the organization's details |
| `org.delete` | Deleting the organization (when it has no projects) |
| `org.manage_members` | Adding and removing members, changing their roles, seeing the organization's access history |
| `org.manage_roles` | Creating, editing and deleting roles |
| `project.create` | Creating projects in the organization, and moving projects into it |
| `project.view` | Viewing projects and everything in them |
| `project.update` | Editing project details and settings, archiving |
| `project.delete` | Deleting projects |
| `project.manage_access` | Managing collaborators and visibility, seeing the project's access history |
| `project.transfer` | Moving projects to another organization |
| `test_case.create` | Creating, importing, branching and suggesting test cases, converting comments into test cases |
| `test_case.update` | Editing test cases, drafts, relations; reviewing suggestions |
| `test_case.delete` | Deleting test cases |
| `test_plan.create` | Creating test plans |
| `test_plan.update` | Editing, assigning, closing and reopening test plans |
| `test_plan.delete` | Deleting test plans |
| `test_run.execute` | Running tests, recording results and attaching evidence |
| `test_run.delete` | Deleting test runs |
| `comment.create` | Commenting, replying and reacting; editing and deleting your own comments |
| `comment.moderate` | Deleting anyone's comments |
| `module.manage` | Creating, editing and freezing features, modules and pages |
| `module.delete` | Deleting features, modules and pages |
| `environment.manage` | Creating and editing environments |
| `environment.delete` | Deleting environments |
| `report.create` | Generating reports |
| `report.delete` | Deleting reports |
| `document.create` | Uploading documents |
| `document.delete` | Deleting documents |
| `tester.manage` | Adding testers and changing their tester roles |
| `tester.remove` | Removing testers |

## Predefined roles

| Role | Permissions |
|---|---|
| **Owner** | Every permission, always. It can't be edited. |
| **Admin** | Everything except `org.delete` |
| **Editor** | `project.create`, `project.view`, `test_case.create`, `test_case.update`, `test_plan.create`, `test_plan.update`, `test_run.execute`, `comment.create`, `module.manage`, `environment.manage`, `report.create`, `document.create`, `tester.manage` |
| **Viewer** | `project.view` |

## Rules

- **Nobody grants more than they have.** A role can only be given, changed or
  taken away by someone who has all of its permissions, and a role can only be
  edited to permissions the editor has. Only owners make owners.
- **Every organization keeps an owner.** The last owner can't leave, be
  removed or be demoted.
- **Predefined roles stay.** They can be customized but not deleted. Custom
  roles can only be deleted when nobody has them.
- **Testers need access.** A tester (lead, engineer, client, ...) describes
  someone's job on a project. Only members of its organization and its
  collaborators can be testers, and losing access ends the tester assignment.
- **Moving a project** needs `project.transfer` on it and `project.create` in
  the new organization. Its collaborators are removed, since their roles
  belong to the old organization.
- **Deleting an account** settles what the account owns first:
  - When someone deletes their own account, it is blocked while they are the
    only owner of an organization with other members (a team, or their
    personal organization once they added people), or while one of their
    personal projects has collaborators. Otherwise their personal projects
    are kept as inactive projects, or deleted if they choose.
  - A super admin deleting someone else picks a new owner from the members of
    each such organization. When nobody else is in it, the super admin
    becomes its owner.

  Memberships and collaborations end but are kept for history.
- **Every change is audited.** Members, roles, collaborators, visibility and
  moves are recorded in `access_audit`, which a database trigger keeps
  append-only.

## Where it is enforced

- **REST:** [`internal/api/routes.go`](../internal/api/routes.go) names the
  permission each route needs and where the request names the project or the
  thing in it (path, query or body). Every one named must pass, so a request
  can't act on a project the user has no access to. Lists that span projects
  are filtered to the visible ones.
- **Uploaded files** (`/uploads/*`) need a signed-in user who can view the
  file's project.
- **GraphQL** returns nothing from projects the user can't see.
- **MCP:** each tool checks the permission for what it does.
- **The web app** asks `GET /v1/projects/{projectID}/access` and
  `GET /v1/orgs/{orgID}/access` for the user's permissions, and only offers
  actions that will succeed. The API enforces the same rules either way.
