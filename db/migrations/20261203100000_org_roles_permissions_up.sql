-- +goose Up
-- Role-based access through organizations (follows up 20261202100000).
--
-- Every project belongs to an organization, and every user has a personal
-- organization for their own projects. Access comes from a role: members of
-- an organization have one role there, and a project can also have
-- collaborators with one of its organization's roles for that project only.
-- Roles are a set of permissions. Every organization starts with the
-- predefined owner, admin, editor and viewer roles; it can change their
-- permissions (except the owner's, which always has every permission) and add
-- its own roles.

-- The permissions the code checks. Roles can only be made from these.
CREATE TABLE permissions (
    key TEXT PRIMARY KEY,
    description TEXT NOT NULL
);

INSERT INTO permissions (key, description) VALUES
    ('org.update', 'Edit the organization''s details'),
    ('org.delete', 'Delete the organization'),
    ('org.manage_members', 'Add and remove members and change their roles'),
    ('org.manage_roles', 'Create, edit and delete roles'),
    ('project.create', 'Create projects in the organization'),
    ('project.view', 'View projects and everything in them'),
    ('project.update', 'Edit project details and settings'),
    ('project.delete', 'Delete projects'),
    ('project.manage_access', 'Manage collaborators and visibility, and see the access history'),
    ('project.transfer', 'Move projects to another organization'),
    ('test_case.create', 'Create, import and branch test cases'),
    ('test_case.update', 'Edit test cases and review suggested ones'),
    ('test_case.delete', 'Delete test cases'),
    ('test_plan.create', 'Create test plans'),
    ('test_plan.update', 'Edit, assign, close and reopen test plans'),
    ('test_plan.delete', 'Delete test plans'),
    ('test_run.execute', 'Run tests, record results and attach evidence'),
    ('test_run.delete', 'Delete test runs'),
    ('comment.create', 'Comment, reply and react; edit and delete own comments'),
    ('comment.moderate', 'Delete anyone''s comments'),
    ('module.manage', 'Create, edit and freeze features, modules and pages'),
    ('module.delete', 'Delete features, modules and pages'),
    ('environment.manage', 'Create and edit environments'),
    ('environment.delete', 'Delete environments'),
    ('report.create', 'Generate reports'),
    ('report.delete', 'Delete reports'),
    ('document.create', 'Upload documents'),
    ('document.delete', 'Delete documents'),
    ('tester.manage', 'Add testers and change their roles'),
    ('tester.remove', 'Remove testers');

-- A personal organization holds one user's own projects; created_by_id is that user
ALTER TABLE orgs ADD COLUMN is_personal BOOLEAN NOT NULL DEFAULT FALSE;
CREATE UNIQUE INDEX uq_orgs_personal ON orgs (created_by_id) WHERE is_personal;

CREATE TABLE org_roles (
    id SERIAL PRIMARY KEY,
    org_id INTEGER NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    -- Stable identifier: owner, admin, editor, viewer, or one made from a custom role's name
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    -- One of the predefined roles; these can be edited but not deleted
    is_predefined BOOLEAN NOT NULL DEFAULT FALSE,
    -- The owner role always has every permission and can't be edited
    is_owner BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE (org_id, key)
);

CREATE TABLE org_role_permissions (
    role_id INTEGER NOT NULL REFERENCES org_roles(id) ON DELETE CASCADE,
    permission TEXT NOT NULL REFERENCES permissions(key),
    PRIMARY KEY (role_id, permission)
);

COMMENT ON TABLE org_roles IS 'Roles of an organization; a role is a set of permissions';

-- Organization members have one role each
ALTER TABLE org_members ALTER COLUMN role DROP NOT NULL;
COMMENT ON COLUMN org_members.role IS 'Deprecated: replaced by role_id';
ALTER TABLE org_members ADD COLUMN role_id INTEGER NULL REFERENCES org_roles(id);
ALTER TABLE org_members ADD COLUMN added_by_id INTEGER NULL REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE org_members ADD COLUMN updated_at TIMESTAMP NOT NULL DEFAULT NOW();

-- Every user gets a personal organization
INSERT INTO orgs (name, created_by_id, created_at, updated_at, is_personal)
SELECT
    COALESCE(NULLIF(TRIM(u.display_name), ''), TRIM(u.first_name || ' ' || u.last_name)),
    u.id, NOW(), NOW(), TRUE
FROM users u;

-- Every organization gets the predefined roles
INSERT INTO org_roles (org_id, key, name, description, is_predefined, is_owner)
SELECT o.id, r.key, r.name, r.description, TRUE, r.key = 'owner'
FROM orgs o
CROSS JOIN (VALUES
    ('owner', 'Owner', 'Full control of the organization and all its projects'),
    ('admin', 'Admin', 'Everything except deleting the organization'),
    ('editor', 'Editor', 'Creates and changes test cases, plans and runs; nothing destructive'),
    ('viewer', 'Viewer', 'Can view projects and their results')
) AS r(key, name, description);

-- The owner role is checked in code and always has every permission, so it
-- has no rows here
INSERT INTO org_role_permissions (role_id, permission)
SELECT r.id, p.key
FROM org_roles r
CROSS JOIN permissions p
WHERE r.key = 'admin' AND p.key <> 'org.delete';

INSERT INTO org_role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM org_roles r
CROSS JOIN (VALUES
    ('project.create'), ('project.view'),
    ('test_case.create'), ('test_case.update'),
    ('test_plan.create'), ('test_plan.update'),
    ('test_run.execute'), ('comment.create'),
    ('module.manage'), ('environment.manage'),
    ('report.create'), ('document.create'),
    ('tester.manage')
) AS p(permission)
WHERE r.key = 'editor';

INSERT INTO org_role_permissions (role_id, permission)
SELECT r.id, 'project.view' FROM org_roles r WHERE r.key = 'viewer';

-- Existing members keep a matching role, or become viewers
UPDATE org_members m
SET role_id = COALESCE(
    (SELECT r.id FROM org_roles r WHERE r.org_id = m.org_id AND r.key = LOWER(TRIM(m.role))),
    (SELECT r.id FROM org_roles r WHERE r.org_id = m.org_id AND r.key = 'viewer')
);

-- Creators of existing team organizations, and every user of their own
-- personal organization, become owners
INSERT INTO org_members (org_id, user_id, role, role_id, created_at, updated_at)
SELECT o.id, o.created_by_id, 'owner', r.id, NOW(), NOW()
FROM orgs o
INNER JOIN org_roles r ON r.org_id = o.id AND r.key = 'owner'
WHERE NOT EXISTS (
    SELECT 1 FROM org_members m
    WHERE m.org_id = o.id AND m.user_id = o.created_by_id AND m.removed_at IS NULL
);

UPDATE org_members m SET role_id = r.id, role = 'owner'
FROM orgs o, org_roles r
WHERE o.id = m.org_id AND o.created_by_id = m.user_id
  AND r.org_id = o.id AND r.key = 'owner' AND m.removed_at IS NULL;

ALTER TABLE org_members ALTER COLUMN role_id SET NOT NULL;
CREATE UNIQUE INDEX uq_org_members_active ON org_members (org_id, user_id) WHERE removed_at IS NULL;
CREATE INDEX idx_org_members_user_active ON org_members (user_id) WHERE removed_at IS NULL;

-- Every project belongs to an organization: existing ones go to their owner's personal organization
ALTER TABLE projects ADD COLUMN org_id INTEGER NULL REFERENCES orgs(id);
UPDATE projects p SET org_id = o.id
FROM orgs o
WHERE o.is_personal AND o.created_by_id = p.owner_user_id;
ALTER TABLE projects ALTER COLUMN org_id SET NOT NULL;
CREATE INDEX idx_projects_org ON projects (org_id);
COMMENT ON COLUMN projects.owner_user_id IS 'The user who created the project; the organization owns it';

-- Project members become collaborators, with one of the project organization's roles
ALTER TABLE project_members RENAME TO project_collaborators;
ALTER INDEX uq_project_members_active RENAME TO uq_project_collaborators_active;
ALTER INDEX idx_project_members_user_active RENAME TO idx_project_collaborators_user_active;
ALTER TABLE project_collaborators ADD COLUMN role_id INTEGER NULL REFERENCES org_roles(id);
UPDATE project_collaborators c SET role_id = r.id
FROM projects p, org_roles r
WHERE p.id = c.project_id AND r.org_id = p.org_id AND r.key = c.role;
-- A project's creator owns its personal organization now, so their own row goes
DELETE FROM project_collaborators c
USING projects p
WHERE p.id = c.project_id AND p.owner_user_id = c.user_id;
ALTER TABLE project_collaborators ALTER COLUMN role_id SET NOT NULL;
ALTER TABLE project_collaborators DROP COLUMN role;
COMMENT ON TABLE project_collaborators IS 'People with access to one project, with one of its organization''s roles';

-- The audit log covers organizations too
ALTER TABLE project_access_audit RENAME TO access_audit;
ALTER INDEX idx_project_access_audit_project RENAME TO idx_access_audit_project;
ALTER TABLE access_audit ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE access_audit ADD COLUMN org_id INTEGER NULL;
CREATE INDEX idx_access_audit_org ON access_audit (org_id, created_at DESC);
ALTER TABLE access_audit DROP CONSTRAINT project_access_audit_action_check;
ALTER TABLE access_audit ADD CONSTRAINT access_audit_action_check CHECK (action IN (
    'member_added',
    'member_removed',
    'role_changed',
    'ownership_transferred',
    'visibility_changed',
    'collaborator_added',
    'collaborator_removed',
    'collaborator_role_changed',
    'project_transferred',
    'role_created',
    'role_updated',
    'role_deleted'
));
COMMENT ON TABLE access_audit IS 'Append-only record of every change to access on an organization or project';

-- +goose Down
ALTER TABLE access_audit DROP CONSTRAINT access_audit_action_check;
DROP INDEX IF EXISTS idx_access_audit_org;
ALTER TABLE access_audit DROP COLUMN org_id;
ALTER INDEX idx_access_audit_project RENAME TO idx_project_access_audit_project;
ALTER TABLE access_audit RENAME TO project_access_audit;
ALTER TABLE project_collaborators ADD COLUMN role TEXT NULL;
UPDATE project_collaborators c SET role = r.key FROM org_roles r WHERE r.id = c.role_id;
ALTER TABLE project_collaborators DROP COLUMN role_id;
ALTER INDEX uq_project_collaborators_active RENAME TO uq_project_members_active;
ALTER INDEX idx_project_collaborators_user_active RENAME TO idx_project_members_user_active;
ALTER TABLE project_collaborators RENAME TO project_members;
DROP INDEX IF EXISTS idx_projects_org;
ALTER TABLE projects DROP COLUMN org_id;
DROP INDEX IF EXISTS idx_org_members_user_active;
DROP INDEX IF EXISTS uq_org_members_active;
ALTER TABLE org_members DROP COLUMN updated_at;
ALTER TABLE org_members DROP COLUMN added_by_id;
ALTER TABLE org_members DROP COLUMN role_id;
DROP TABLE IF EXISTS org_role_permissions;
DROP TABLE IF EXISTS org_roles;
DELETE FROM orgs WHERE is_personal;
DROP INDEX IF EXISTS uq_orgs_personal;
ALTER TABLE orgs DROP COLUMN is_personal;
DROP TABLE IF EXISTS permissions;
