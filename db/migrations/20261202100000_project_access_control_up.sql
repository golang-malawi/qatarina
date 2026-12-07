-- +goose Up
-- Project-level access control, as agreed in discussion #464.
-- A project is public or private; members have one of three roles, and every
-- change to who has access is written to an append-only audit log.

-- Every existing project is public today and stays public
UPDATE projects SET is_public = TRUE WHERE is_public IS NULL;

CREATE TABLE project_members (
    id SERIAL PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('admin', 'editor', 'viewer')),
    -- Empty when the system added the member, e.g. the owner at project creation
    added_by_id INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    -- Ended memberships are kept for history; empty while the membership is active
    removed_at TIMESTAMP NULL
);

-- One active membership per user per project
CREATE UNIQUE INDEX uq_project_members_active
    ON project_members (project_id, user_id)
    WHERE removed_at IS NULL;

CREATE INDEX idx_project_members_user_active
    ON project_members (user_id)
    WHERE removed_at IS NULL;

COMMENT ON TABLE project_members IS 'Who has access to a project, and with which role';
COMMENT ON COLUMN project_members.role IS 'admin, editor or viewer';

-- The audit log has no foreign keys on purpose: entries must outlive the
-- projects and users they mention, and must never be changed by a cascade.
CREATE TABLE project_access_audit (
    id BIGSERIAL PRIMARY KEY,
    project_id INTEGER NOT NULL,
    actor_user_id INTEGER NULL,
    target_user_id INTEGER NULL,
    action TEXT NOT NULL CHECK (action IN (
        'member_added',
        'member_removed',
        'role_changed',
        'ownership_transferred',
        'visibility_changed'
    )),
    old_value TEXT NULL,
    new_value TEXT NULL,
    reason TEXT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_project_access_audit_project
    ON project_access_audit (project_id, created_at DESC);

COMMENT ON TABLE project_access_audit IS 'Append-only record of every change to access on a project';

-- +goose StatementBegin
CREATE FUNCTION project_access_audit_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'project_access_audit is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_project_access_audit_append_only
    BEFORE UPDATE OR DELETE ON project_access_audit
    FOR EACH ROW EXECUTE FUNCTION project_access_audit_append_only();

-- Every project owner becomes an admin of their project
INSERT INTO project_members (project_id, user_id, role, created_at, updated_at)
SELECT p.id, p.owner_user_id, 'admin', p.created_at, NOW()
FROM projects p;

-- Active testers become editors so they can keep running tests
INSERT INTO project_members (project_id, user_id, role, created_at, updated_at)
SELECT DISTINCT ON (pt.project_id, pt.user_id)
    pt.project_id, pt.user_id, 'editor', COALESCE(pt.created_at, NOW()), NOW()
FROM project_testers pt
INNER JOIN projects p ON p.id = pt.project_id
WHERE pt.is_active
  AND pt.user_id <> p.owner_user_id;

INSERT INTO project_access_audit (project_id, target_user_id, action, new_value, reason)
SELECT m.project_id, m.user_id, 'member_added', m.role,
    CASE WHEN m.role = 'admin'
        THEN 'migrated: existing project owner'
        ELSE 'migrated: existing project tester'
    END
FROM project_members m;

-- +goose Down
DROP TABLE IF EXISTS project_access_audit;
DROP FUNCTION IF EXISTS project_access_audit_append_only();
DROP TABLE IF EXISTS project_members;
