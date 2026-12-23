-- name: ListUsers :many
SELECT * FROM users
WHERE deleted_at IS NULL
ORDER BY created_at DESC;

-- name: SearchUsers :many
SELECT * FROM users
WHERE deleted_at IS NULL
AND (
    first_name ILIKE '%' || $1 || '%'
    OR last_name ILIKE '%' || $1 || '%'
    OR display_name ILIKE '%' || $1 || '%'
    OR email ILIKE '%' || $1 || '%'
);

-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: UserExists :one
SELECT EXISTS(SELECT id FROM users WHERE id = $1);

-- name: IsUserActive :one
SELECT EXISTS(SELECT id FROM users WHERE id = $1 AND is_activated AND deleted_at IS NULL);

-- name: FindUserLoginByEmail :one
SELECT id, display_name, email, password, last_login_at FROM users WHERE email = $1 AND is_activated AND deleted_at IS NULL;

-- name: UpdateUserLastLogin :execrows
UPDATE users SET last_login_at = $1 WHERE id = $2 AND is_activated AND deleted_at IS NULL;

-- name: UpdateUser :exec
UPDATE users SET
    first_name = $2, last_name = $3, display_name = $4, phone = $5,
    org_id = $6, country_iso = $7, city = $8, address = $9, updated_at = $10
WHERE id = $1;

-- name: ChangeUserPassword :exec
UPDATE users
SET password = $2, updated_at = $3
WHERE id = $1;

-- name: CreateInvite :exec
INSERT INTO invites (sender_email, receiver_email, token, expires_at)
VALUES ($1, $2, $3, $4);

-- name: CreateUser :one
INSERT INTO users (
    first_name, last_name, display_name, email, password, phone,
    org_id, country_iso, city, address,
    is_activated, is_reviewed, is_super_admin, is_verified,
    last_login_at, email_confirmed_at, created_at, updated_at, deleted_at
)
VALUES(
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10,
    $11, $12, $13, $14,
    $15, $16, $17, $18, $19
)
RETURNING id;

-- name: DeleteUser :execrows
-- Soft delete: users are referenced by projects, test runs, comments, etc.,
-- so a hard DELETE would violate foreign keys and erase history.
UPDATE users
SET is_activated = FALSE, deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListProjects :many
SELECT * FROM projects ORDER BY created_at DESC;

-- name: SearchProject :many
SELECT * FROM projects
WHERE title ILIKE '%' || $1 || '%';

-- name: GetProject :one
SELECT * FROM projects WHERE id = $1;

-- name: UpdateProject :execrows
UPDATE projects SET
    title = $2,
    code = $3,
    description = $4,
    website_url = $5,
    version = $6,
    github_url = $7,
    owner_user_id = $8,
    parent_project_id = $9,
    automated_testing_enabled = $10,
    supported_runners = $11,
    updated_at = NOW()
WHERE id = $1;

-- name: DeleteProject :execrows
DELETE FROM projects WHERE id = $1;

-- name: CreateProject :one
INSERT INTO projects (
    title, code, description, version, is_active, is_public, website_url,
    github_url, trello_url, jira_url, monday_url,
    owner_user_id, created_at, updated_at, deleted_at,
    automated_testing_enabled, supported_runners, org_id
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11,
    $12, $13, $14, $15,
    $16, $17, $18
)
RETURNING id;

-- name: ArchiveProject :one
UPDATE projects
SET is_active = false
WHERE id = $1
RETURNING *;

-- name: UnarchiveProject :one
UPDATE projects
SET is_active = true
WHERE id = $1
RETURNING *;

-- name: AddProjectTestCaseTemplate :exec
UPDATE projects
SET testcase_template = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: GetProjectTestCaseTemplate :one
SELECT testcase_template FROM projects WHERE id = $1;

-- name: UpdateAutomatedTesting :exec
UPDATE projects
SET
    automated_testing_enabled = $2,
    supported_runners = $3,
    updated_at = NOW()
WHERE id = $1;

-- name: ListTestCases :many
SELECT * FROM test_cases ORDER BY created_at DESC;

-- name: GetTestCase :one
SELECT * FROM test_cases WHERE id = $1;

-- name: GetTestCaseWithParent :one
SELECT
  tc.id,
  tc.project_id,
  tc.created_by_id,
  tc.kind,
  tc.code,
  tc.feature_or_module,
  tc.title,
  tc.description,
  tc.preconditions,
  tc.external_id,
  tc.is_draft,
  tc.tags,
  tc.created_at,
  tc.updated_at,
  tc.runner,
  tc.script_path,
  tc.parent_test_case_id,
  tc.priority,
  parent.code AS parent_code,
  parent.title AS parent_title
FROM test_cases tc
LEFT JOIN test_cases parent ON parent.id = tc.parent_test_case_id
WHERE tc.id = $1;

-- name: ListTestCasesByProject :many
SELECT * FROM test_cases WHERE project_id = $1;

-- name: ListTestCasesByPlan :many
SELECT
  tc.id,
  tc.code,
  tc.title,
  tc.priority,
  MAX(pc.urgency)::priority_level AS urgency,
  array_agg(pc.assigned_to_id)::bigint[] AS assigned_tester_ids
FROM test_cases tc
INNER JOIN test_plan_cases pc ON pc.test_case_id = tc.id
WHERE pc.test_plan_id = $1
GROUP BY tc.id, tc.code, tc.title, tc.priority
ORDER BY MAX(pc.urgency) DESC, tc.priority DESC, tc.code ASC;

-- name: ListScriptTestCasesByPlan :many
SELECT tc.*
FROM test_cases tc
INNER JOIN test_plan_cases pc ON pc.test_case_id = tc.id
WHERE pc.test_plan_id = $1
  AND tc.script_path IS NOT NULL
  AND tc.runner IS NOT NULL;

-- name: GetTestCasesWithPlanInfo :many
SELECT
    tc.id AS test_case_id,
    tc.title,
    tc.project_id,
    tc.created_by_id,
    tc.kind,
    tc.code,
    tc.feature_or_module,
    tc.description,
    tc.is_draft,
    tc.tags,
    tc.created_at,
    tc.updated_at,
    tp.id AS plan_id,
    tp.description AS plan_name,
    array_agg(tr.assigned_to_id)::bigint[] AS tester_ids
FROM test_cases tc
LEFT JOIN test_runs tr ON tr.test_case_id = tc.id
LEFT JOIN test_plans tp ON tp.id = tr.test_plan_id
WHERE tr.test_plan_id = $1
GROUP BY tc.id, tp.id, tp.description;

-- name: ListTestCasesByCreator :many
SELECT * FROM test_cases WHERE created_by_id = $1;

-- name: ListTestCasesByAssignedUser :many
SELECT
  tc.id AS test_case_id,
  tc.kind,
  tc.code,
  tc.feature_or_module,
  tc.title,
  tc.description,
  tc.is_draft,
  tc.tags,
  tc.created_by_id,
  tc.created_at AS test_case_created_at,
  tc.updated_at AS test_case_updated_at,
  tc.project_id,
  pc.test_plan_id,
  pc.assigned_to_id,
  tp.environment_id,
  COALESCE(BOOL_OR(tr.is_closed), false)::boolean AS is_closed
FROM test_cases tc
INNER JOIN test_plan_cases pc ON pc.test_case_id = tc.id
INNER JOIN test_plans tp ON tp.id = pc.test_plan_id
LEFT JOIN test_runs tr ON tr.test_case_id = tc.id AND tr.test_plan_id = pc.test_plan_id
WHERE pc.assigned_to_id = $1
  AND (
    sqlc.arg(include_closed)::bool = true
    OR COALESCE(tr.is_closed, false) = false
  )
GROUP BY tc.id, pc.test_plan_id, pc.assigned_to_id, tp.environment_id
ORDER BY tc.created_at DESC
LIMIT $2 OFFSET $3;

-- name: IsTestCaseLinkedToProject :one
SELECT EXISTS(
    SELECT * FROM test_cases WHERE project_id = $1
);

-- name: IsTestCaseUsedInTestPlan :one
SELECT EXISTS(
    SELECT 1 FROM test_runs WHERE test_case_id = $1
);

-- name: IsTestCaseUsedInTestRun :one
SELECT EXISTS(
    SELECT 1 FROM test_runs WHERE test_case_id = $1
);

-- name: SearchTestCases :many
SELECT * FROM test_cases
WHERE title ILIKE '%' || $1 || '%'
OR code ILIKE '%' || $1 || '%';

-- name: DeleteTestCase :execrows
DELETE FROM test_cases WHERE id = $1;

-- name: CountTestCasesNotLinkedToProject :one
SELECT COUNT(*) FROM test_cases
RIGHT OUTER JOIN test_plans p ON p.test_case_id = test_cases.id
WHERE p.project_id IS NULL;

-- name: CreateTestCase :one
INSERT INTO test_cases (
    id, kind, code, feature_or_module, title, description, parent_test_case_id,
    is_draft, tags, created_by_id, created_at, updated_at, project_id, suggested, runner, script_path,
    priority, preconditions, external_id
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12, $13, $14, $15, $16,
    $17, $18, $19
)
RETURNING id;

-- name: FindTestCasesByProjectID :many
SELECT
  tc.id,
  tc.project_id,
  tc.created_by_id,
  tc.kind,
  tc.code,
  tc.feature_or_module,
  tc.title,
  tc.description,
  tc.is_draft,
  tc.tags,
  tc.created_at,
  tc.updated_at,
  CASE WHEN tr.is_closed THEN 'closed' ELSE 'open' END AS status,
  tr.result_state,
  tr.is_closed,
  tr.tested_by_id,
  tr.notes
FROM test_cases tc
JOIN test_runs tr ON tr.test_case_id = tc.id
WHERE tc.project_id = sqlc.arg(project_id)
  AND (tc.suggested IS NULL OR tc.suggested = false)
  AND (tr.is_closed = sqlc.arg(is_closed) OR sqlc.arg(is_closed) IS NULL)
  AND tr.result_state = ANY(sqlc.arg(result_states)::test_run_state[]);

-- name: TestCaseCountByProjectPaged :one
SELECT COUNT(*)
FROM test_cases
WHERE project_id = sqlc.arg(project_id)
  AND (suggested IS NULL OR suggested = false)
  AND (sqlc.arg(search)::text = ''
    OR code ILIKE '%' || sqlc.arg(search)::text || '%'
    OR title ILIKE '%' || sqlc.arg(search)::text || '%'
    OR description ILIKE '%' || sqlc.arg(search)::text || '%'
    OR feature_or_module ILIKE '%' || sqlc.arg(search)::text || '%');

-- name: TestCaseListByAssignedUser :many
-- The user's inbox has one row per assignment, so a test case assigned to the user in
-- two test plans shows twice. Without include_closed it only lists open assignments:
-- the test case has no closed run in the plan and the plan is not closed.
SELECT
  tc.id,
  tc.kind,
  tc.code,
  tc.feature_or_module,
  tc.title,
  tc.description,
  tc.preconditions,
  tc.external_id,
  tc.is_draft,
  tc.tags,
  tc.created_by_id,
  tc.created_at,
  tc.updated_at,
  tc.project_id,
  pc.test_plan_id::int AS test_plan_id,
  pc.assigned_to_id::int AS assigned_to_id,
  COALESCE(tp.environment_id, 0)::int AS environment_id,
  COALESCE(tp.description, '')::text AS test_plan_name,
  COALESCE(tp.is_complete, false)::boolean AS is_test_plan_closed,
  EXISTS (
    SELECT 1 FROM test_runs tr
    WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
  )::boolean AS is_closed,
  (pc.viewed_at IS NOT NULL)::boolean AS is_viewed,
  tc.priority,
  pc.urgency,
  COALESCE(p.title, '')::text AS project_title,
  COALESCE(e.name, '')::text AS environment_name
FROM test_plan_cases pc
INNER JOIN test_cases tc ON tc.id = pc.test_case_id
INNER JOIN test_plans tp ON tp.id = pc.test_plan_id
LEFT JOIN projects p ON p.id = tc.project_id
LEFT JOIN environments e ON e.id = tp.environment_id
WHERE pc.assigned_to_id = sqlc.arg(user_id)
  AND (sqlc.arg(include_closed)::bool OR (
    NOT EXISTS (
      SELECT 1 FROM test_runs tr
      WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
    )
    AND tp.is_complete IS NOT TRUE
  ))
  AND (NOT sqlc.arg(not_run_only)::bool OR NOT EXISTS (
    SELECT 1 FROM test_runs tr
    WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id
  ))
  AND (sqlc.arg(projects)::int[] IS NULL OR tc.project_id = ANY(sqlc.arg(projects)::int[]))
  AND (sqlc.arg(environment_id)::int = 0 OR tp.environment_id = sqlc.arg(environment_id)::int)
  AND (sqlc.arg(filter_test_plan_id)::bigint = 0 OR pc.test_plan_id = sqlc.arg(filter_test_plan_id)::bigint)
  AND (sqlc.arg(module)::text = '' OR tc.feature_or_module = sqlc.arg(module)::text)
  AND (NOT sqlc.arg(unread_only)::bool OR pc.viewed_at IS NULL)
  AND (
    sqlc.arg(search)::text = ''
    OR tc.title ILIKE '%' || sqlc.arg(search)::text || '%'
    OR tc.code ILIKE '%' || sqlc.arg(search)::text || '%'
    OR tc.feature_or_module ILIKE '%' || sqlc.arg(search)::text || '%'
  )
ORDER BY pc.test_plan_id DESC, tc.created_at DESC, tc.id DESC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- Distinct projects, environments, test plans and modules found in the user's inbox,
-- used to fill the inbox filter dropdowns. Same open/closed rule as the list.
-- With projects set, environments, test plans and modules only come from those
-- projects; the project list always covers the whole inbox so the choice can change.
-- Test plans are listed newest first, the rest by name.
-- name: TestCaseInboxFilterOptions :many
WITH inbox AS (
  SELECT DISTINCT tc.project_id, tc.feature_or_module, tp.environment_id, pc.test_plan_id
  FROM test_plan_cases pc
  INNER JOIN test_cases tc ON tc.id = pc.test_case_id
  INNER JOIN test_plans tp ON tp.id = pc.test_plan_id
  WHERE pc.assigned_to_id = sqlc.arg(user_id)
    AND (sqlc.arg(include_closed)::bool OR (
      NOT EXISTS (
        SELECT 1 FROM test_runs tr
        WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
      )
      AND tp.is_complete IS NOT TRUE
    ))
),
in_projects AS (
  SELECT * FROM inbox
  WHERE sqlc.arg(projects)::int[] IS NULL OR project_id = ANY(sqlc.arg(projects)::int[])
)
SELECT kind, value, label FROM (
  SELECT 'project'::text AS kind, p.id::text AS value, p.title::text AS label
  FROM inbox i INNER JOIN projects p ON p.id = i.project_id
  UNION
  SELECT 'environment'::text, e.id::text, e.name::text
  FROM in_projects i INNER JOIN environments e ON e.id = i.environment_id
  UNION
  SELECT 'module'::text, i.feature_or_module::text, i.feature_or_module::text
  FROM in_projects i WHERE COALESCE(i.feature_or_module, '') <> ''
  UNION
  -- The id tells apart test plans with the same description
  SELECT 'test_plan'::text, tp.id::text, (COALESCE(NULLIF(tp.description, ''), 'Test plan') || ' (#' || tp.id || ')')::text
  FROM in_projects i INNER JOIN test_plans tp ON tp.id = i.test_plan_id
) options
ORDER BY kind, CASE WHEN kind = 'test_plan' THEN -value::bigint ELSE 0 END, label;

-- name: TestCaseGetByAssignedUser :one
-- One assignment from the user's inbox. With test_plan_id 0 it picks the user's open
-- assignment of the test case, or the latest one when all of them are closed.
SELECT
  tc.id,
  tc.kind,
  tc.code,
  tc.feature_or_module,
  tc.title,
  tc.description,
  tc.preconditions,
  tc.external_id,
  tc.is_draft,
  tc.tags,
  tc.created_by_id,
  tc.created_at,
  tc.updated_at,
  tc.project_id,
  pc.test_plan_id::int AS test_plan_id,
  pc.assigned_to_id::int AS assigned_to_id,
  COALESCE(tp.environment_id, 0)::int AS environment_id,
  COALESCE(tp.description, '')::text AS test_plan_name,
  COALESCE(tp.is_complete, false)::boolean AS is_test_plan_closed,
  EXISTS (
    SELECT 1 FROM test_runs tr
    WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
  )::boolean AS is_closed,
  (pc.viewed_at IS NOT NULL)::boolean AS is_viewed,
  tc.priority,
  pc.urgency
FROM test_plan_cases pc
INNER JOIN test_cases tc ON tc.id = pc.test_case_id
INNER JOIN test_plans tp ON tp.id = pc.test_plan_id
WHERE pc.assigned_to_id = sqlc.arg(user_id)
  AND pc.test_case_id = sqlc.arg(test_case_id)
  AND (sqlc.arg(test_plan_id)::bigint = 0 OR pc.test_plan_id = sqlc.arg(test_plan_id)::bigint)
ORDER BY (
    NOT EXISTS (
      SELECT 1 FROM test_runs tr
      WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
    )
    AND tp.is_complete IS NOT TRUE
  ) DESC, pc.test_plan_id DESC
LIMIT 1;

-- Neighbours of an assignment in the user's inbox, in the same order and with the
-- same filters as TestCaseListByAssignedUser, so Previous/Next follow the list the
-- user is looking at. The current assignment is always included so navigation still
-- works when it is closed or no longer matches the filters.
-- name: TestCaseInboxNavigation :one
WITH inbox AS (
  SELECT pc.test_case_id, pc.test_plan_id, tc.created_at
  FROM test_plan_cases pc
  INNER JOIN test_cases tc ON tc.id = pc.test_case_id
  INNER JOIN test_plans tp ON tp.id = pc.test_plan_id
  WHERE pc.assigned_to_id = sqlc.arg(user_id)::bigint
    AND (
      (pc.test_case_id = sqlc.arg(test_case_id)::uuid AND pc.test_plan_id = sqlc.arg(test_plan_id)::bigint)
      OR (
        (sqlc.arg(include_closed)::bool OR (
          NOT EXISTS (
            SELECT 1 FROM test_runs tr
            WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
          )
          AND tp.is_complete IS NOT TRUE
        ))
        AND (NOT sqlc.arg(not_run_only)::bool OR NOT EXISTS (
          SELECT 1 FROM test_runs tr
          WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id
        ))
        AND (sqlc.arg(projects)::int[] IS NULL OR tc.project_id = ANY(sqlc.arg(projects)::int[]))
        AND (sqlc.arg(environment_id)::int = 0 OR tp.environment_id = sqlc.arg(environment_id)::int)
        AND (sqlc.arg(filter_test_plan_id)::bigint = 0 OR pc.test_plan_id = sqlc.arg(filter_test_plan_id)::bigint)
        AND (sqlc.arg(module)::text = '' OR tc.feature_or_module = sqlc.arg(module)::text)
        AND (NOT sqlc.arg(unread_only)::bool OR pc.viewed_at IS NULL)
        AND (
          sqlc.arg(search)::text = ''
          OR tc.title ILIKE '%' || sqlc.arg(search)::text || '%'
          OR tc.code ILIKE '%' || sqlc.arg(search)::text || '%'
          OR tc.feature_or_module ILIKE '%' || sqlc.arg(search)::text || '%'
        )
      )
    )
),
ordered AS (
  SELECT
    test_case_id,
    test_plan_id,
    LAG(test_case_id) OVER w AS previous_id,
    LAG(test_plan_id) OVER w AS previous_test_plan_id,
    LEAD(test_case_id) OVER w AS next_id,
    LEAD(test_plan_id) OVER w AS next_test_plan_id,
    ROW_NUMBER() OVER w AS position,
    COUNT(*) OVER () AS total
  FROM inbox
  WINDOW w AS (ORDER BY test_plan_id DESC, created_at DESC, test_case_id DESC)
)
SELECT
  COALESCE(previous_id::text, '')::text AS previous_id,
  COALESCE(previous_test_plan_id, 0)::bigint AS previous_test_plan_id,
  COALESCE(next_id::text, '')::text AS next_id,
  COALESCE(next_test_plan_id, 0)::bigint AS next_test_plan_id,
  position,
  total
FROM ordered
WHERE test_case_id = sqlc.arg(test_case_id)::uuid
  AND test_plan_id = sqlc.arg(test_plan_id)::bigint;

-- Must use the same filters as TestCaseListByAssignedUser so pagination totals match the rows.
-- name: TestCaseCountByAssignedUser :one
SELECT COUNT(*)
FROM test_plan_cases pc
INNER JOIN test_cases tc ON tc.id = pc.test_case_id
INNER JOIN test_plans tp ON tp.id = pc.test_plan_id
WHERE pc.assigned_to_id = sqlc.arg(user_id)
  AND (sqlc.arg(include_closed)::bool OR (
    NOT EXISTS (
      SELECT 1 FROM test_runs tr
      WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
    )
    AND tp.is_complete IS NOT TRUE
  ))
  AND (NOT sqlc.arg(not_run_only)::bool OR NOT EXISTS (
    SELECT 1 FROM test_runs tr
    WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id
  ))
  AND (sqlc.arg(projects)::int[] IS NULL OR tc.project_id = ANY(sqlc.arg(projects)::int[]))
  AND (sqlc.arg(environment_id)::int = 0 OR tp.environment_id = sqlc.arg(environment_id)::int)
  AND (sqlc.arg(filter_test_plan_id)::bigint = 0 OR pc.test_plan_id = sqlc.arg(filter_test_plan_id)::bigint)
  AND (sqlc.arg(module)::text = '' OR tc.feature_or_module = sqlc.arg(module)::text)
  AND (NOT sqlc.arg(unread_only)::bool OR pc.viewed_at IS NULL)
  AND (
    sqlc.arg(search)::text = ''
    OR tc.title ILIKE '%' || sqlc.arg(search)::text || '%'
    OR tc.code ILIKE '%' || sqlc.arg(search)::text || '%'
    OR tc.feature_or_module ILIKE '%' || sqlc.arg(search)::text || '%'
  );

-- name: TestCaseCountUnseenByAssignedUser :one
-- Counts the open assignments in the user's inbox they have not viewed yet
SELECT COUNT(*)
FROM test_plan_cases pc
INNER JOIN test_plans tp ON tp.id = pc.test_plan_id
WHERE pc.assigned_to_id = sqlc.arg(user_id)
  AND pc.viewed_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM test_runs tr
    WHERE tr.test_case_id = pc.test_case_id AND tr.test_plan_id = pc.test_plan_id AND tr.is_closed
  )
  AND tp.is_complete IS NOT TRUE
  -- Projects the user can still see; NULL counts every project
  AND (sqlc.narg(projects)::int[] IS NULL OR tp.project_id = ANY(sqlc.narg(projects)::int[]));

-- name: MarkAssignedTestCaseViewed :exec
-- Marks the user's assignment of a test case in one test plan as viewed, or in every
-- test plan when test_plan_id is 0
UPDATE test_plan_cases
SET viewed_at = now()
WHERE test_case_id = sqlc.arg(test_case_id)
  AND assigned_to_id = sqlc.arg(user_id)
  AND (sqlc.arg(test_plan_id)::bigint = 0 OR test_plan_id = sqlc.arg(test_plan_id)::bigint)
  AND viewed_at IS NULL;

-- name: MarkAssignedTestCaseUnread :exec
-- Marks the user's assignment of a test case in one test plan as unread, or in every
-- test plan when test_plan_id is 0
UPDATE test_plan_cases
SET viewed_at = NULL
WHERE test_case_id = sqlc.arg(test_case_id)
  AND assigned_to_id = sqlc.arg(user_id)
  AND (sqlc.arg(test_plan_id)::bigint = 0 OR test_plan_id = sqlc.arg(test_plan_id)::bigint);

-- name: TestCaseListByProjectPaged :many
SELECT *
FROM test_cases
WHERE project_id = sqlc.arg(project_id)
  AND (suggested IS NULL OR suggested = false)
  AND (sqlc.arg(search)::text = '' OR title ILIKE '%' || sqlc.arg(search)::text || '%' OR code ILIKE '%' || sqlc.arg(search)::text || '%')
ORDER BY created_at DESC
LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: ListTestCasesBySelection :many
-- Test cases picked in a project's test case list: the given test_case_ids, or with
-- select_all every test case the list shows for the search, minus the excluded ones
SELECT *
FROM test_cases
WHERE project_id = sqlc.arg(project_id)::int
  AND (suggested IS NULL OR suggested = false)
  AND (
    (sqlc.arg(select_all)::bool
      AND (sqlc.arg(search)::text = '' OR title ILIKE '%' || sqlc.arg(search)::text || '%' OR code ILIKE '%' || sqlc.arg(search)::text || '%')
      AND NOT (id = ANY(sqlc.arg(excluded_test_case_ids)::uuid[])))
    OR (NOT sqlc.arg(select_all)::bool AND id = ANY(sqlc.arg(test_case_ids)::uuid[]))
  )
ORDER BY created_at ASC, id ASC;

-- name: DeleteTestCasesByIDs :execrows
DELETE FROM test_cases WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: GetLatestCodeByPrefix :one
SELECT code FROM test_cases
WHERE code LIKE $1 || '%'
ORDER BY code DESC
LIMIT 1
FOR UPDATE;

-- name: GetNextTestCaseSequence :one
UPDATE test_case_sequences
SET current_val = current_val +1,
last_generated_at = now()
WHERE project_id = $1 AND prefix = $2
RETURNING current_val;

-- name: InitTestCaseSequence :exec
WITH project_lock AS MATERIALIZED (
    SELECT id
    FROM projects
    WHERE id = $1
    FOR UPDATE
)
INSERT INTO test_case_sequences (project_id, prefix, current_val, last_generated_at)
SELECT $1, $2, CASE
       WHEN EXISTS (
           SELECT 1 FROM test_case_sequences
           WHERE project_id = $1 AND prefix = $2
       ) THEN 0
       ELSE (
           SELECT COALESCE(MAX(CASE
               WHEN suffix ~ '^[0-9]+$'
                   AND LENGTH(LTRIM(suffix, '0')) BETWEEN 1 AND 19
                   AND (LENGTH(LTRIM(suffix, '0')) < 19 OR LTRIM(suffix, '0') <= '9223372036854775806')
              THEN LTRIM(suffix, '0')::bigint
           END), 0)
           FROM (
               SELECT SUBSTRING(UPPER(code) FROM LENGTH(UPPER($2)) + 1) AS suffix
               FROM test_cases
               WHERE project_id = $1
                 AND LEFT(UPPER(code), LENGTH(UPPER($2))) = UPPER($2)
           ) existing_codes
       )
       END,
       now()
FROM project_lock
ON CONFLICT (project_id, prefix) DO NOTHING;

-- name: UpdateTestCase :exec
UPDATE test_cases SET
kind = $2,
code = $3,
feature_or_module = $4,
title = $5,
description = $6,
is_draft = $7,
tags = $8,
updated_at = $9,
runner = $10,
script_path = $11,
priority = $12,
preconditions = $13,
external_id = $14
WHERE id = $1;

-- name: GetTestCaseByCode :one
SELECT * FROM test_cases
WHERE project_id = $1 AND code = $2;

-- name: SetTestCaseDraftStatus :exec
UPDATE test_cases
SET is_draft = $2, updated_at = NOW()
WHERE id = $1;

-- name: FindAllSuggestedByProject :many
SELECT * FROM test_cases WHERE project_id = $1 AND suggested = $2;

-- name: UpdateSuggestedFlag :exec
UPDATE test_cases SET suggested = $2 WHERE id = $1;

-- name: ListTestPlans :many
SELECT * FROM test_plans ORDER BY created_at DESC;

-- name: TransferTestCase :exec
UPDATE test_cases
SET project_id = $2,
    code = $3,
    feature_or_module = $4,
    updated_at = NOW()
WHERE id = $1;

-- name: ListTestPlansByProject :many
SELECT * FROM test_plans WHERE project_id = $1;

-- name: GetTestPlan :one
SELECT tp.id, tp.project_id, tp.assigned_to_id, tp.created_by_id, tp.updated_by_id,
       tp.kind, tp.description, tp.environment_id, tp.start_at, tp.closed_at, tp.scheduled_end_at,
       tp.num_failures, tp.is_complete, tp.is_locked, tp.has_report,
       tp.created_at, tp.updated_at,
       COUNT(DISTINCT tr.test_case_id) AS num_test_cases
FROM test_plans tp
LEFT JOIN test_runs tr ON tp.id = tr.test_plan_id
WHERE tp.id = $1
GROUP BY tp.id;

-- name: DeleteTestPlan :execrows
DELETE FROM test_plans WHERE id = $1;

-- name: DeleteAllTestPlansInProject :execrows
DELETE FROM test_plans WHERE project_id = $1;

-- name: CloseTestPlan :execrows
-- Closing a test plan also locks it. Plans that are already closed are left alone,
-- so when two requests close a plan at once only one of them updates it
UPDATE test_plans
SET is_complete = TRUE,
is_locked = TRUE,
closed_at = $2,
updated_at = $2
WHERE id = $1
  AND is_complete IS NOT TRUE;

-- name: CloseTestPlanAndTestRuns :execrows
-- Same as CloseTestPlan, and in the same statement closes the plan's test runs that
-- are still open, including ones still waiting for a result. Either both happen or
-- neither does. Plans that are already closed, and their test runs, are left alone.
WITH closed_test_runs AS (
  UPDATE test_runs
  SET is_closed = TRUE,
  updated_at = $2
  WHERE test_runs.test_plan_id = $1
    AND test_runs.is_closed IS NOT TRUE
    AND EXISTS (SELECT 1 FROM test_plans open_plan WHERE open_plan.id = $1 AND open_plan.is_complete IS NOT TRUE)
)
UPDATE test_plans
SET is_complete = TRUE,
is_locked = TRUE,
closed_at = $2,
updated_at = $2
WHERE test_plans.id = $1
  AND test_plans.is_complete IS NOT TRUE;

-- name: ReopenTestPlan :execrows
UPDATE test_plans
SET is_complete = FALSE,
is_locked = FALSE,
closed_at = NULL,
updated_at = NOW()
WHERE id = $1;

-- name: IsTestPlanLocked :one
SELECT COALESCE(is_locked, FALSE)::bool AS is_locked
FROM test_plans
WHERE id = $1;

-- name: IsTestRunPlanLocked :one
-- Whether the test run belongs to a locked test plan, false for test runs outside a plan
SELECT COALESCE(tp.is_locked, FALSE)::bool AS is_locked
FROM test_runs tr
LEFT JOIN test_plans tp ON tp.id = tr.test_plan_id
WHERE tr.id = $1;

-- name: IsTestRunResultPlanLocked :one
-- Whether the test run result belongs to a locked test plan
SELECT COALESCE(tp.is_locked, FALSE)::bool AS is_locked
FROM test_run_results r
INNER JOIN test_runs tr ON tr.id = r.test_run_id
LEFT JOIN test_plans tp ON tp.id = tr.test_plan_id
WHERE r.id = $1;

-- name: CanReopenTestPlan :one
-- The plan creator, the project owner and super admins may reopen a test plan
SELECT (
    EXISTS (
        SELECT 1
        FROM test_plans tp
        INNER JOIN projects p ON p.id = tp.project_id
        WHERE tp.id = sqlc.arg(test_plan_id)::bigint
          AND (tp.created_by_id = sqlc.arg(user_id)::int OR p.owner_user_id = sqlc.arg(user_id)::int)
    )
    OR EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = sqlc.arg(user_id)::int AND COALESCE(u.is_super_admin, FALSE)
    )
)::bool AS can_reopen;

-- name: AddTestCaseToPlan :exec
INSERT INTO test_plan_cases (test_plan_id, test_case_id, assigned_to_id, urgency)
VALUES (
    sqlc.arg(test_plan_id), sqlc.arg(test_case_id), sqlc.arg(assigned_to_id),
    COALESCE(
        sqlc.narg(urgency)::priority_level,
        (SELECT pc.urgency FROM test_plan_cases pc
         WHERE pc.test_plan_id = sqlc.arg(test_plan_id) AND pc.test_case_id = sqlc.arg(test_case_id)
         LIMIT 1),
        'medium'
    )
)
ON CONFLICT DO NOTHING;

-- name: AddProjectTestCasesToPlan :execrows
-- Adds every (non-suggested) test case in a project matching the search filter to a
-- test plan, assigning each one to all the given testers, without loading the cases.
-- Drafts are skipped because they cannot be assigned to testers
INSERT INTO test_plan_cases (test_plan_id, test_case_id, assigned_to_id, urgency)
SELECT
    sqlc.arg(test_plan_id)::bigint,
    tc.id,
    u.user_id,
    COALESCE(
        (SELECT pc.urgency FROM test_plan_cases pc
         WHERE pc.test_plan_id = sqlc.arg(test_plan_id)::bigint AND pc.test_case_id = tc.id
         LIMIT 1),
        'medium'
    )
FROM test_cases tc
CROSS JOIN unnest(sqlc.arg(user_ids)::bigint[]) AS u(user_id)
WHERE tc.project_id = sqlc.arg(project_id)::int
  AND (tc.suggested IS NULL OR tc.suggested = false)
  AND tc.is_draft IS NOT TRUE
  AND (sqlc.arg(search)::text = '' OR tc.title ILIKE '%' || sqlc.arg(search)::text || '%' OR tc.code ILIKE '%' || sqlc.arg(search)::text || '%')
  AND NOT (tc.id = ANY(sqlc.arg(excluded_test_case_ids)::uuid[]))
ON CONFLICT DO NOTHING;

-- name: UpdateTestPlanCaseUrgency :execrows
UPDATE test_plan_cases
SET urgency = sqlc.arg(urgency)
WHERE test_plan_id = sqlc.arg(test_plan_id)
  AND test_case_id = sqlc.arg(test_case_id);

-- name: ChangeEnvironment :exec
UPDATE test_plans
SET environment_id = $2,
    updated_at = NOW()
WHERE id = $1;

-- name: GetTestRunStatesForPlan :many
SELECT result_state, is_closed FROM test_runs WHERE test_plan_id = $1;

-- name: CreateTestPlan :one
INSERT INTO test_plans (
    project_id, assigned_to_id, created_by_id, updated_by_id,
    kind, description, environment_id, start_at, closed_at, scheduled_end_at,
    num_test_cases, num_failures, is_complete, is_locked, has_report,
    created_at, updated_at
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8,
    $9, $10, $11, $12, $13, $14, $15, $16, $17
)
RETURNING id;

-- name: ListTestRuns :many
SELECT * FROM test_runs ORDER BY created_at DESC;

-- name: ListTestRunsByPlan :many
SELECT
    tr.id,
    tr.project_id,
    tr.test_plan_id,
    tr.test_case_id,
    tr.owner_id,
    tr.tested_by_id,
    tr.assigned_to_id,
    tr.code,
    tr.result_state,
    tr.is_closed,
    tr.notes,
    tr.actual_result,
    tr.expected_result,
    tr.tested_on,
    tr.created_at,
    tr.updated_at,
    tr.environment_id,
    u.display_name AS executed_by,
    (
      SELECT id
      FROM test_run_results trr
      WHERE trr.test_run_id = tr.id
      ORDER BY trr.created_at DESC
      LIMIT 1
    ) AS latest_result_id,
    (
      SELECT COUNT(*)
      FROM test_run_attachments tra
      JOIN test_run_results trr ON tra.test_run_result_id = trr.id
      WHERE trr.test_run_id = tr.id
    ) AS attachment_count,
    tc.title AS test_case_title,
    tc.code AS test_case_code
FROM test_runs tr
JOIN test_cases tc ON tr.test_case_id = tc.id
JOIN users u ON tr.tested_by_id = u.id
WHERE tr.test_plan_id = $1
ORDER BY tr.created_at DESC;

-- name: ListTestRunsAssignedToUser :many
SELECT * FROM test_runs WHERE assigned_to_id = $1;

-- name: ListTestRunsByOwner :many
SELECT * FROM test_runs WHERE owner_id = $1;

-- name: ListTestRunsByProject :many
SELECT * FROM test_runs WHERE project_id = $1;

-- name: GetTestRun :one
SELECT * FROM test_runs WHERE id = $1;

-- name: GetTestRunForUpdate :one
SELECT * FROM test_runs WHERE id = $1 FOR UPDATE;

-- name: GetTestRunResultBySubmissionID :one
SELECT id FROM test_run_results WHERE test_run_id = $1 AND submission_id = $2;

-- name: GetTestRunSiblingsForUpdate :many
SELECT id, is_closed
FROM test_runs
WHERE test_case_id = sqlc.arg(test_case_id)::uuid
  AND test_plan_id = sqlc.arg(test_plan_id)::int
  AND id <> sqlc.arg(test_run_id)::uuid
ORDER BY id
FOR UPDATE;

-- name: TestCaseHasClosedRun :one
SELECT EXISTS (
    SELECT 1
    FROM test_runs
    WHERE test_case_id = sqlc.arg(test_case_id)::uuid
      AND test_plan_id = NULLIF(sqlc.arg(test_plan_id)::int, 0)
      AND is_closed IS TRUE
);

-- name: DeleteTestRun :execrows
DELETE FROM test_runs WHERE id = $1;

-- name: DeleteAllTestRunsInProject :execrows
DELETE FROM test_runs WHERE project_id = $1;

-- name: CreateNewTestRun :one
INSERT INTO test_runs (
id, project_id, test_plan_id, test_case_id, owner_id, tested_by_id, assigned_to_id, code, created_at, updated_at,
result_state, is_closed, assignee_can_change_code, notes,reactions, tested_on, expected_result, environment_id
)
VALUES (
@id, @project_id, NULLIF(@test_plan_id, 0), @test_case_id, @owner_id, @tested_by_id, @assigned_to_id, @code, @created_at, @updated_at,
'pending', false, false, 'None', '{}'::jsonb, now(), 'Test to Pass', @environment_id
)
RETURNING id;

-- name: CommitTestRunResult :one
UPDATE test_runs SET
    tested_by_id = $2,
    updated_at = $3,
    result_state = $4,
    is_closed = $5,
    notes = $6,
    tested_on = $7,
    actual_result = $8,
    expected_result = $9,
    environment_id = $10
WHERE id = $1
  AND is_closed IS NOT TRUE
RETURNING id;

-- name: InsertTestRunResult :one
INSERT INTO test_run_results (
    id, test_run_id, submission_id, status, result, notes, executed_by, executed_at, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING id;

-- name: InsertTestRunAttachment :execrows
-- project_id is taken from the result's test run; no row is inserted if the result does not exist
INSERT INTO test_run_attachments (
    id, test_run_result_id, project_id, uploaded_by, file_name, file_type, file_size, storage_key, storage_url, created_at
)
SELECT
    sqlc.arg(id)::uuid, trr.id, tr.project_id, sqlc.arg(uploaded_by)::int,
    sqlc.arg(file_name)::text, sqlc.arg(file_type)::text, sqlc.arg(file_size)::bigint,
    sqlc.arg(storage_key)::text, sqlc.arg(storage_url)::text, sqlc.arg(created_at)::timestamp
FROM test_run_results trr
JOIN test_runs tr ON tr.id = trr.test_run_id
WHERE trr.id = sqlc.arg(test_run_result_id)::uuid;

-- name: ListTestRunAttachments :many
SELECT id, test_run_result_id, file_name, file_type, file_size, storage_key, storage_url, created_at
FROM test_run_attachments
WHERE test_run_result_id = $1
ORDER BY created_at DESC;

-- name: AssignTesterToProject :execrows
INSERT INTO project_testers (
    project_id, user_id, role, is_active, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, now(), now()
)
-- A tester removed earlier is kept as an inactive row; adding them again reactivates it
ON CONFLICT (project_id, user_id) DO UPDATE SET
    role = EXCLUDED.role, is_active = EXCLUDED.is_active, updated_at = now();

-- name: SearchProjectTesters :many
SELECT
project_testers.*,
u.display_name AS tester_name
FROM project_testers
INNER JOIN users u On u.id = project_testers.user_id
WHERE project_testers.role ILIKE '%' || $1 || '%';

-- name: DeleteProjectTester :execrows
DELETE FROM project_testers WHERE user_id = $1;

-- name: GetTesterByID :one
SELECT
pt.*,
p.title as project,
u.display_name as tester_name,
u.email as tester_email,
u.last_login_at as tester_last_login_at
FROM project_testers pt
INNER JOIN users u ON u.id = pt.user_id
INNER JOIN projects p ON p.id = pt.project_id
WHERE pt.user_id = $1;

-- name: UpdateProjectTesterRole :execrows
UPDATE project_testers SET role = $2 WHERE user_id = $1;

-- name: GetAllProjectTesters :many
SELECT
    pt.*,
    p.title AS project,
    u.display_name AS tester_name,
    u.email AS tester_email,
    u.last_login_at AS tester_last_login_at
FROM project_testers pt
INNER JOIN users u ON u.id = pt.user_id
INNER JOIN projects p ON p.id = pt.project_id
WHERE pt.is_active
ORDER BY pt.created_at DESC;

-- name: GetTestersByProject :many
SELECT
project_testers.*,
p.title as project,
u.display_name as tester_name,
u.email as tester_email,
u.last_login_at as tester_last_login_at
FROM project_testers
INNER JOIN users u ON u.id = project_testers.user_id
INNER JOIN projects p ON p.id = project_testers.project_id
WHERE project_id = $1 AND project_testers.is_active;

-- name: CreateProjectModules :one
INSERT INTO modules(
    project_id, name, code, priority, type, description, parent_module_id, created_at, updated_at
)VALUES($1, $2, $3, $4, $5, $6, $7, now(), now()
)
RETURNING *;

-- name: GetOneModule :one
SELECT * FROM modules
WHERE id = $1;

-- name: GetAllModules :many
SELECT * FROM modules
ORDER BY created_at DESC;

-- name: UpdateProjectModule :execrows
UPDATE modules SET name = $2, code = $3, priority = $4, type = $5, description = $6, parent_module_id = $7, updated_at = now()
WHERE id = $1;

-- name: DeleteProjectModule :execrows
DELETE FROM modules WHERE id = $1;

-- name: GetProjectModules :many
SELECT * FROM modules
WHERE project_id = $1;

-- name: GetModuleDepth :one
-- Returns the level of a module in its hierarchy, where top-level modules are at level 1
WITH RECURSIVE ancestors AS (
    SELECT m.id, m.parent_module_id, 1 AS level
    FROM modules m
    WHERE m.id = $1
    UNION ALL
    SELECT p.id, p.parent_module_id, a.level + 1
    FROM modules p
    INNER JOIN ancestors a ON p.id = a.parent_module_id
    WHERE a.level < 100
)
SELECT MAX(level)::integer AS depth FROM ancestors;

-- name: GetModuleDescendants :many
-- Returns all modules below the given module, with their level relative to it (children are at level 1)
WITH RECURSIVE descendants AS (
    SELECT m.id, 1 AS level
    FROM modules m
    WHERE m.parent_module_id = $1
    UNION ALL
    SELECT c.id, d.level + 1
    FROM modules c
    INNER JOIN descendants d ON c.parent_module_id = d.id
    WHERE d.level < 100
)
SELECT id::integer AS id, level::integer AS level FROM descendants;

-- name: SetModuleFrozen :execrows
UPDATE modules SET
    is_frozen = sqlc.arg(is_frozen)::bool,
    frozen_at = CASE WHEN sqlc.arg(is_frozen)::bool THEN now() ELSE NULL END,
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: ListTestCasesInFrozenModules :many
-- Returns the test cases among the given IDs whose module is frozen or sits below a frozen module.
-- Test cases refer to their module by name or code in feature_or_module
WITH RECURSIVE frozen AS (
    SELECT m.id, m.project_id, m.name, m.code, 1 AS level
    FROM modules m
    WHERE m.is_frozen
    UNION ALL
    SELECT c.id, c.project_id, c.name, c.code, f.level + 1
    FROM modules c
    INNER JOIN frozen f ON c.parent_module_id = f.id
    WHERE f.level < 100
)
SELECT DISTINCT tc.id, tc.code
FROM test_cases tc
INNER JOIN frozen f ON f.project_id = tc.project_id
    AND lower(trim(tc.feature_or_module)) IN (lower(f.name), lower(f.code))
WHERE tc.id = ANY(sqlc.arg(test_case_ids)::uuid[])
ORDER BY tc.code;

-- name: ListDraftTestCases :many
-- Returns the test cases among the given IDs that are still drafts
SELECT id, code
FROM test_cases
WHERE id = ANY(sqlc.arg(test_case_ids)::uuid[])
  AND is_draft = true
ORDER BY code;

-- name: ListDraftTestCasesBySelection :many
-- Returns the drafts among the test cases picked in a project's test case list, using
-- the same selection as ListTestCasesBySelection
SELECT id, code
FROM test_cases
WHERE project_id = sqlc.arg(project_id)::int
  AND is_draft = true
  AND (suggested IS NULL OR suggested = false)
  AND (
    (sqlc.arg(select_all)::bool
      AND (sqlc.arg(search)::text = '' OR title ILIKE '%' || sqlc.arg(search)::text || '%' OR code ILIKE '%' || sqlc.arg(search)::text || '%')
      AND NOT (id = ANY(sqlc.arg(excluded_test_case_ids)::uuid[])))
    OR (NOT sqlc.arg(select_all)::bool AND id = ANY(sqlc.arg(test_case_ids)::uuid[]))
  )
ORDER BY code;

-- name: CreatePage :one
INSERT INTO pages(parent_page_id, page_version, org_id, project_id, code, title, file_path, content, page_type, mime_type, has_embedded_media, external_content_url, notion_url, last_edited_by, created_by, created_at, updated_at, deleted_at
) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, now(), now(), now()) RETURNING *;

-- name: GetPage :one
SELECT * FROM pages WHERE id = $1;

-- name: GetAllPages :many
SELECT * FROM pages
ORDER BY created_at DESC;

-- name: UpdatePage :exec
UPDATE pages SET parent_page_id = $2, page_version = $3, org_id = $4, project_id = $5, code = $6, title = $7, file_path = $8, content = $9, page_type = $10, mime_type = $11, has_embedded_media = $12, external_content_url = $13, notion_url = $14, last_edited_by = $15, created_by = $16
WHERE id = $1;

-- name: DeletePage :execrows
DELETE FROM pages WHERE id = $1;

-- name: GetProjectCount :one
-- Counts only the projects the dashboard's viewer can see
SELECT COUNT(*) FROM projects WHERE (sqlc.arg(all_projects)::bool OR id = ANY(sqlc.arg(project_ids)::int[]));

-- name: GetTesterCount :one
SELECT COUNT(DISTINCT user_id) FROM project_testers WHERE is_active = true AND (sqlc.arg(all_projects)::bool OR project_id = ANY(sqlc.arg(project_ids)::int[]));

-- name: GetTesterCountByProject :one
SELECT COUNT(DISTINCT user_id) FROM project_testers WHERE project_id = $1 AND is_active = true;

-- name: GetTestCaseCount :one
SELECT COUNT(*) FROM test_cases WHERE (sqlc.arg(all_projects)::bool OR project_id = ANY(sqlc.arg(project_ids)::int[]));

-- name: CountTestCasesByProject :one
SELECT COUNT(*) FROM test_cases WHERE project_id = $1;

-- name: CountCompletedTestCasesByProject :one
SELECT COUNT(DISTINCT tc.id)
FROM test_cases tc
JOIN test_runs tr ON tr.test_case_id = tc.id
WHERE tc.project_id = $1;

-- name: CountTestRunsByResultState :one
SELECT COUNT(*)
FROM test_runs
WHERE project_id = $1 AND result_state = $2;

-- name: GetTestCasesWithTestersByPlan :many
SELECT
    tc.id AS test_case_id,
    tc.title,
    tr.test_plan_id,
    array_agg(tr.assigned_to_id)::bigint[] AS tester_ids
FROM test_cases tc
INNER JOIN test_runs tr ON tr.test_case_id = tc.id
WHERE tr.test_plan_id = $1
GROUP BY tc.id, tc.title, tr.test_plan_id;

-- name: GetTestPlanCount :one
SELECT COUNT(*) FROM test_plans WHERE (sqlc.arg(all_projects)::bool OR project_id = ANY(sqlc.arg(project_ids)::int[]));

-- name: GetTestPlanStatusRatio :one
SELECT
COUNT(*) FILTER (WHERE is_complete = true) AS closed,
COUNT(*) FILTER (WHERE is_complete = false) AS open
FROM test_plans
WHERE (sqlc.arg(all_projects)::bool OR project_id = ANY(sqlc.arg(project_ids)::int[]));

-- name: GetRecentProjects :many
SELECT id, title AS name, updated_at
FROM projects
WHERE (sqlc.arg(all_projects)::bool OR id = ANY(sqlc.arg(project_ids)::int[]))
ORDER BY updated_at DESC
LIMIT 5;

-- name: IsTestCaseActive :one
SELECT is_draft FROM test_cases WHERE id = $1;

-- name: LockTestCaseForUpdate :one
SELECT is_draft FROM test_cases WHERE id = $1 FOR UPDATE;

-- name: ExecuteTestRun :exec
UPDATE test_runs
SET result_state = $2,
tested_by_id = $3,
notes = $4,
actual_result = $5,
expected_result = $6,
environment_id = $7,
tested_on = NOW(),
updated_at = NOW()
WHERE id = $1;

-- name: CloseTestRun :exec
UPDATE test_runs
SET is_closed = TRUE,
updated_at = NOW()
WHERE id = $1;

-- name: IsTestPlanActive :one
SELECT closed_at, is_complete
FROM test_plans
WHERE id = $1;

-- name: GetTestPlanRunStats :one
SELECT
    COUNT(*) FILTER (WHERE result_state = 'passed') AS passed_count,
    COUNT(*) FILTER (WHERE result_state = 'failed') AS failed_count,
    COUNT(*) FILTER (WHERE result_state = 'pending') AS pending_count,
    -- Testers assigned to the plan's test cases, including those who have not
    -- recorded anything yet (0 marks assignments without a tester)
    (
        SELECT COUNT(DISTINCT pc.assigned_to_id)
        FROM test_plan_cases pc
        WHERE pc.test_plan_id = sqlc.narg(test_plan_id)::int AND pc.assigned_to_id <> 0
    ) AS assigned_testers_count,
    -- Each test case assigned to each tester, and how many of those the tester has
    -- recorded a result for (the same rule as GetTestPlanTesterProgress)
    (
        SELECT COUNT(*)
        FROM test_plan_cases pc
        WHERE pc.test_plan_id = sqlc.narg(test_plan_id)::int AND pc.assigned_to_id <> 0
    ) AS assignments_count,
    (
        SELECT COUNT(*)
        FROM test_plan_cases pc
        WHERE pc.test_plan_id = sqlc.narg(test_plan_id)::int AND pc.assigned_to_id <> 0
          AND EXISTS (
              SELECT 1 FROM test_runs tr
              WHERE tr.test_plan_id = pc.test_plan_id
                AND tr.test_case_id = pc.test_case_id
                AND (tr.tested_by_id = pc.assigned_to_id OR tr.assigned_to_id = pc.assigned_to_id)
                AND tr.result_state IN ('passed', 'failed')
          )
    ) AS tested_assignments_count
FROM test_runs
WHERE test_plan_id = sqlc.narg(test_plan_id);

-- Progress of each tester on a test plan, counted from their assignments.
-- A test case can be assigned to several testers and each of them tests it, so
-- an assignment only counts the runs of that tester: the ones they recorded, or
-- the ones made for them (assigned to them) when someone else recorded the
-- result on their behalf. Another tester's run, e.g. from before the case was
-- reassigned, does not count.
-- An assigned test case is tested once a result (passed or failed) has been
-- recorded for it at least once, recording it again does not change the count,
-- and reviewed once one of those runs has been closed by the plan owner. A run
-- without a result yet (pending) does not count. Test cases without a tester
-- (assigned_to_id 0) are left out.
-- name: GetTestPlanTesterProgress :many
SELECT
    pc.assigned_to_id::bigint AS tester_id,
    COALESCE(
        NULLIF(TRIM(CONCAT(u.first_name, ' ', u.last_name)), ''),
        NULLIF(u.display_name, ''),
        u.email,
        ''
    )::text AS tester_name,
    COUNT(*)::bigint AS assigned_count,
    COUNT(*) FILTER (WHERE EXISTS (
        SELECT 1 FROM test_runs tr
        WHERE tr.test_plan_id = pc.test_plan_id
          AND tr.test_case_id = pc.test_case_id
          AND (tr.tested_by_id = pc.assigned_to_id OR tr.assigned_to_id = pc.assigned_to_id)
          AND tr.result_state IN ('passed', 'failed')
    ))::bigint AS tested_count,
    COUNT(*) FILTER (WHERE EXISTS (
        SELECT 1 FROM test_runs tr
        WHERE tr.test_plan_id = pc.test_plan_id
          AND tr.test_case_id = pc.test_case_id
          AND (tr.tested_by_id = pc.assigned_to_id OR tr.assigned_to_id = pc.assigned_to_id)
          AND tr.result_state IN ('passed', 'failed')
          AND tr.is_closed
    ))::bigint AS reviewed_count
FROM test_plan_cases pc
LEFT JOIN users u ON u.id = pc.assigned_to_id
WHERE pc.test_plan_id = $1 AND pc.assigned_to_id <> 0
GROUP BY pc.assigned_to_id, u.first_name, u.last_name, u.display_name, u.email
ORDER BY pc.assigned_to_id;

-- name: GetTestCaseExecutionSummary :many
SELECT
    tr.test_case_id,
    COUNT(*) AS usage_count,
    SUM(CASE WHEN trr.status = 'passed' THEN 1 ELSE 0 END) AS success_count,
    SUM(CASE WHEN trr.status = 'failed' THEN 1 ELSE 0 END) AS failure_count
FROM test_run_results trr
INNER JOIN test_runs tr ON tr.id = trr.test_run_id
WHERE trr.executed_by = $1
GROUP BY tr.test_case_id;

-- name: CreateOrg :one
INSERT INTO orgs (  name, address, country, github_url, website_url, created_by_id, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, now(), now())
RETURNING id, name, address, country, github_url, website_url, created_by_id, created_at, updated_at;

-- name: GetOrgByID :one
SELECT id, name, address, country, github_url, website_url, created_by_id, created_at, updated_at
FROM orgs
WHERE id = $1;

-- name: ListOrgs :many
SELECT id, name, address, country, github_url, website_url, created_by_id,  created_at, updated_at
FROM orgs
ORDER BY name;

-- name: UpdateOrg :exec
UPDATE orgs SET name = $2, address = $3, country = $4, github_url = $5, website_url = $6, updated_at = now()
WHERE id = $1;

-- name: DeleteOrg :exec
DELETE FROM orgs WHERE id = $1;

-- name: CreateEnvironment :one
INSERT INTO environments (
    project_id, name, description, base_url, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, now(), now()
) RETURNING *;

-- name: ListEnvironmentsByProject :many
SELECT * FROM environments WHERE project_id = $1 ORDER BY name;

-- name: GetEnvironment :one
SELECT * FROM environments WHERE id = $1;

-- name: DeleteEnvironment :execrows
DELETE FROM environments WHERE id = $1 AND project_id = $2;

-- name: UpdateEnvironment :execrows
UPDATE environments SET name = $1, base_url = $2, description = $3, updated_at = now() WHERE id = $4 AND project_id = $5;

-- name: ListReportsByProject :many
SELECT * FROM reports WHERE project_id = $1 ORDER BY created_at DESC;

-- name: GetReport :one
SELECT * FROM reports WHERE id = $1;

-- name: CreateReport :one
INSERT INTO reports (id, project_id, test_plan_id, name, type, status, created_at, file_path)
VALUES ($1, $2, $3, $4, $5, $6, NOW(), $7)
RETURNING *;

-- name: GetLatestTestPlanReport :one
SELECT * FROM reports
WHERE test_plan_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: RefreshTestPlanHasReport :exec
-- Sets has_report from whether any report is linked to the test plan
UPDATE test_plans tp
SET has_report = EXISTS (SELECT 1 FROM reports r WHERE r.test_plan_id = sqlc.arg(test_plan_id)::bigint)
WHERE tp.id = sqlc.arg(test_plan_id)::bigint;

-- name: DeleteReport :execrows
DELETE FROM reports WHERE id = $1;

-- name: UpdateReportStatus :exec
UPDATE reports SET status = $2, updated_at = NOW() WHERE id = $1;

-- name: UpdateReportFilePath :exec
UPDATE reports SET file_path = $2 WHERE id = $1;

-- name: GetReportCountSummary :one
SELECT
    COUNT(*) AS total,
    COUNT(*) FILTER (WHERE status = 'Completed') AS completed,
    COUNT(*) FILTER (WHERE status = 'In Progress') AS in_progress,
    COUNT(*) FILTER (WHERE status = 'Failed') AS failed
FROM reports WHERE project_id = $1;

-- name: CountRootComments :one
SELECT COUNT(*) FROM test_plan_comments
WHERE test_plan_id = $1 AND parent_comment_id IS NULL;

-- name: ListCommentThreadsPage :many
-- Returns a page of top-level comments, newest first, together with all of their replies
WITH RECURSIVE roots AS (
    SELECT r.id FROM test_plan_comments r
    WHERE r.test_plan_id = sqlc.arg(test_plan_id) AND r.parent_comment_id IS NULL
    ORDER BY r.created_at DESC, r.id DESC
    LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset)
), thread AS (
    SELECT roots.id FROM roots
    UNION ALL
    SELECT c.id FROM test_plan_comments c JOIN thread t ON c.parent_comment_id = t.id
)
SELECT
    c.id,
    c.test_plan_id,
    c.parent_comment_id,
    c.user_id,
    u.display_name,
    c.content,
    c.created_at,
    c.updated_at
FROM test_plan_comments c
JOIN users u ON u.id = c.user_id
WHERE c.id IN (SELECT thread.id FROM thread)
ORDER BY c.created_at DESC, c.id DESC;

-- name: GetComment :one
SELECT
    c.id,
    c.test_plan_id,
    c.parent_comment_id,
    c.user_id,
    u.display_name,
    c.content,
    c.created_at,
    c.updated_at
FROM test_plan_comments c
JOIN users u ON u.id = c.user_id
WHERE c.id = $1;

-- name: CreateComment :one
INSERT INTO test_plan_comments (id, test_plan_id, parent_comment_id, user_id, content, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
RETURNING
    id,
    test_plan_id,
    parent_comment_id,
    user_id,
    content,
    created_at,
    updated_at;

-- name: DeleteComment :execrows
DELETE FROM test_plan_comments WHERE id = $1;

-- name: UpdateCommentContent :execrows
UPDATE test_plan_comments
SET content = sqlc.arg(content), updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: DeleteCommentAttachmentsExcept :many
-- Removes the attachments of a comment that are not in keep_ids, returning their file paths
DELETE FROM test_plan_comment_attachments
WHERE comment_id = sqlc.arg(comment_id)
  AND NOT (id = ANY(sqlc.arg(keep_ids)::uuid[]))
RETURNING storage_path;

-- name: SetCommentReaction :exec
INSERT INTO test_plan_comment_reactions (comment_id, user_id, emoji, created_at)
VALUES (sqlc.arg(comment_id), sqlc.arg(user_id), sqlc.arg(emoji), NOW())
ON CONFLICT (comment_id, user_id) DO UPDATE SET emoji = EXCLUDED.emoji, created_at = NOW();

-- name: DeleteCommentReaction :execrows
DELETE FROM test_plan_comment_reactions
WHERE comment_id = sqlc.arg(comment_id) AND user_id = sqlc.arg(user_id);

-- name: ListCommentReactionsByComments :many
SELECT r.comment_id, r.user_id, u.display_name, r.emoji
FROM test_plan_comment_reactions r
JOIN users u ON u.id = r.user_id
WHERE r.comment_id = ANY(sqlc.arg(comment_ids)::uuid[])
ORDER BY r.created_at ASC;

-- name: CreateCommentAttachment :one
INSERT INTO test_plan_comment_attachments (
    id, test_plan_id, uploaded_by_id, file_name, content_type, file_size, storage_path, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
RETURNING *;

-- name: GetCommentAttachment :one
SELECT * FROM test_plan_comment_attachments WHERE id = $1;

-- name: LinkCommentAttachments :execrows
UPDATE test_plan_comment_attachments
SET comment_id = sqlc.arg(comment_id)
WHERE id = ANY(sqlc.arg(attachment_ids)::uuid[])
  AND test_plan_id = sqlc.arg(test_plan_id)
  AND uploaded_by_id = sqlc.arg(uploaded_by_id)
  AND comment_id IS NULL;

-- name: ListCommentAttachmentsByComments :many
SELECT * FROM test_plan_comment_attachments
WHERE comment_id = ANY(sqlc.arg(comment_ids)::uuid[])
ORDER BY created_at ASC;

-- name: ListCommentThreadAttachmentPaths :many
WITH RECURSIVE thread AS (
    SELECT c.id FROM test_plan_comments c WHERE c.id = $1
    UNION ALL
    SELECT c.id FROM test_plan_comments c JOIN thread t ON c.parent_comment_id = t.id
)
SELECT a.storage_path FROM test_plan_comment_attachments a
WHERE a.comment_id IN (SELECT id FROM thread);

-- name: GetCommentProject :one
-- The project of the test plan a comment is on
SELECT p.id, p.code
FROM test_plan_comments c
JOIN test_plans tp ON tp.id = c.test_plan_id
JOIN projects p ON p.id = tp.project_id
WHERE c.id = $1;

-- name: ConvertCommentToTestCase :one
-- test_kind has no comment-specific kind, so the test case is a general one,
-- and it gets the project's next code like any other test case
INSERT INTO test_cases (
    id, project_id, created_by_id, kind, code, title, description,
    is_draft, created_at, updated_at
)
SELECT
    sqlc.arg(new_test_id)::uuid,
    tp.project_id,
    c.user_id,
    'general',
    sqlc.arg(code)::text,
    'From Comment',
    c.content,
    false,
    NOW(),
    NOW()
FROM test_plan_comments c
JOIN test_plans tp ON tp.id = c.test_plan_id
WHERE c.id = $1
RETURNING id;

-- name: CreateTestCaseRelation :one
INSERT INTO test_case_relations (
    id, test_case_id, related_test_case_id, relation_kind, created_by_id, created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
RETURNING id;

-- name: ListTestCaseRelations :many
-- Relations in both directions; "other" is the test case on the opposite side to test_case_id
SELECT
  r.id,
  r.test_case_id,
  r.related_test_case_id,
  r.relation_kind,
  r.created_by_id,
  r.created_at,
  r.updated_at,
  (r.test_case_id = sqlc.arg(test_case_id))::boolean AS is_outgoing,
  o.id AS other_id,
  o.code AS other_code,
  o.title AS other_title,
  o.project_id AS other_project_id
FROM test_case_relations r
INNER JOIN test_cases o ON o.id = CASE
  WHEN r.test_case_id = sqlc.arg(test_case_id) THEN r.related_test_case_id
  ELSE r.test_case_id
END
WHERE r.test_case_id = sqlc.arg(test_case_id) OR r.related_test_case_id = sqlc.arg(test_case_id)
ORDER BY r.created_at, r.id;

-- name: DeleteTestCaseRelation :execrows
DELETE FROM test_case_relations
WHERE id = sqlc.arg(id)
  AND (test_case_id = sqlc.arg(test_case_id) OR related_test_case_id = sqlc.arg(test_case_id));

-- name: ListDocumentsByProject :many
SELECT * FROM project_documents 
WHERE project_id = $1 
ORDER BY created_at DESC;

-- name: GetProjectDocument :one
SELECT * FROM project_documents 
WHERE id = $1;

-- name: CreateProjectDocument :one
INSERT INTO project_documents (
    id, project_id, uploader_id, name, file_path, file_size, mime_type, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, NOW(), NOW()
)
RETURNING *;

-- name: DeleteProjectDocument :execrows
DELETE FROM project_documents WHERE id = $1;
-- name: ListUntestedTestCasesByProject :many
-- Test cases with no recorded result (passed or failed) yet. With a test plan,
-- only the plan's test cases are listed and only results in that plan count.
SELECT * FROM test_cases
WHERE project_id = sqlc.arg(project_id)::int
  AND (suggested IS NULL OR suggested = false)
  AND (
    sqlc.narg(test_plan_id)::bigint IS NULL
    OR EXISTS (
      SELECT 1 FROM test_plan_cases tpc
      WHERE tpc.test_case_id = test_cases.id
        AND tpc.test_plan_id = sqlc.narg(test_plan_id)::bigint
    )
  )
  AND NOT EXISTS (
    SELECT 1 FROM test_runs tr
    WHERE tr.test_case_id = test_cases.id
      AND tr.result_state <> 'pending'
      AND (sqlc.narg(test_plan_id)::bigint IS NULL OR tr.test_plan_id = sqlc.narg(test_plan_id)::bigint)
  )
ORDER BY created_at DESC, id DESC;

-- name: ListFailedTestCasesByProject :many
-- Test cases whose most recently recorded result is a failure, with that result.
-- With a test plan, only results recorded in that plan count.
SELECT
  tc.id,
  tc.code,
  tc.title,
  tc.feature_or_module,
  tc.priority,
  tr.id AS test_run_id,
  tr.test_plan_id,
  tr.tested_by_id,
  COALESCE(u.display_name, '')::text AS tested_by,
  tr.actual_result,
  tr.notes,
  tr.updated_at AS failed_at
FROM test_cases tc
JOIN LATERAL (
  SELECT r.id, r.test_plan_id, r.tested_by_id, r.result_state, r.actual_result, r.notes, r.updated_at
  FROM test_runs r
  WHERE r.test_case_id = tc.id
    AND r.result_state <> 'pending'
    AND (sqlc.narg(test_plan_id)::bigint IS NULL OR r.test_plan_id = sqlc.narg(test_plan_id)::bigint)
  ORDER BY r.updated_at DESC NULLS LAST, r.id DESC
  LIMIT 1
) tr ON true
LEFT JOIN users u ON u.id = tr.tested_by_id
WHERE tc.project_id = sqlc.arg(project_id)::int
  AND tr.result_state = 'failed'
ORDER BY tr.updated_at DESC NULLS LAST, tc.id DESC;

-- name: ListProjectTestRuns :many
-- A project's test runs, most recently updated first, optionally narrowed to a
-- test plan, a test case or a result state.
SELECT
  tr.id,
  tr.project_id,
  tr.test_plan_id,
  tr.test_case_id,
  tc.code AS test_case_code,
  tc.title AS test_case_title,
  tr.tested_by_id,
  COALESCE(u.display_name, '')::text AS tested_by,
  tr.assigned_to_id,
  tr.result_state,
  tr.is_closed,
  tr.notes,
  tr.actual_result,
  tr.expected_result,
  tr.tested_on,
  tr.environment_id,
  tr.created_at,
  tr.updated_at
FROM test_runs tr
JOIN test_cases tc ON tc.id = tr.test_case_id
LEFT JOIN users u ON u.id = tr.tested_by_id
WHERE tr.project_id = sqlc.arg(project_id)::int
  AND (sqlc.narg(test_plan_id)::bigint IS NULL OR tr.test_plan_id = sqlc.narg(test_plan_id)::bigint)
  AND (sqlc.narg(test_case_id)::uuid IS NULL OR tr.test_case_id = sqlc.narg(test_case_id)::uuid)
  AND (sqlc.narg(result_state)::test_run_state IS NULL OR tr.result_state = sqlc.narg(result_state)::test_run_state)
ORDER BY tr.updated_at DESC NULLS LAST, tr.id DESC
LIMIT sqlc.arg(page_limit)::int OFFSET sqlc.arg(page_offset)::int;

-- name: ListTestRunResults :many
-- Every result recorded against a test run, newest first
SELECT
  trr.id,
  trr.status,
  trr.result,
  trr.notes,
  trr.executed_by,
  COALESCE(u.display_name, '')::text AS executed_by_name,
  trr.executed_at
FROM test_run_results trr
LEFT JOIN users u ON u.id = trr.executed_by
WHERE trr.test_run_id = $1
ORDER BY trr.executed_at DESC, trr.id DESC;

-- name: CreateTestRunComment :one
INSERT INTO test_runs_comments (test_run_id, author_id, content, created_at)
VALUES (sqlc.arg(test_run_id), sqlc.arg(author_id), sqlc.arg(content), NOW())
RETURNING id, created_at;

-- name: ListTestRunComments :many
SELECT
  c.id,
  c.author_id,
  COALESCE(u.display_name, '')::text AS author_name,
  c.content,
  c.created_at
FROM test_runs_comments c
LEFT JOIN users u ON u.id = c.author_id
WHERE c.test_run_id = $1
ORDER BY c.created_at, c.id;

-- name: UpdateTestPlanDetails :execrows
-- Updates the editable details of a test plan, leaving its counters, status and
-- assignments untouched
UPDATE test_plans SET
  kind = sqlc.arg(kind),
  description = sqlc.arg(description),
  environment_id = sqlc.narg(environment_id),
  start_at = sqlc.arg(start_at),
  scheduled_end_at = sqlc.arg(scheduled_end_at),
  updated_by_id = sqlc.arg(updated_by_id),
  updated_at = NOW()
WHERE id = sqlc.arg(id);

-- ---------------------------------------------------------------------------
-- Access control: organizations, roles and permissions (discussion #464)
-- ---------------------------------------------------------------------------

-- name: IsUserSuperAdmin :one
SELECT COALESCE(is_super_admin, FALSE)::boolean FROM users WHERE id = $1;

-- name: ListPermissions :many
SELECT key, description FROM permissions ORDER BY key;

-- name: GetProjectAccess :one
-- A project's visibility and organization, and the user's role in the
-- organization and as a collaborator on the project (0 when they have none)
SELECT
  p.id AS project_id,
  p.org_id,
  COALESCE(p.is_public, TRUE)::boolean AS is_public,
  COALESCE(p.is_active, TRUE)::boolean AS is_active,
  o.is_personal,
  o.name AS org_name,
  COALESCE(mr.id, 0)::int AS member_role_id,
  COALESCE(mr.name, '')::text AS member_role_name,
  COALESCE(mr.is_owner, FALSE)::boolean AS member_is_owner,
  COALESCE(cr.id, 0)::int AS collaborator_role_id,
  COALESCE(cr.name, '')::text AS collaborator_role_name,
  COALESCE(cr.is_owner, FALSE)::boolean AS collaborator_is_owner
FROM projects p
INNER JOIN orgs o ON o.id = p.org_id
LEFT JOIN org_members m ON m.org_id = p.org_id AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL
LEFT JOIN org_roles mr ON mr.id = m.role_id
LEFT JOIN project_collaborators c ON c.project_id = p.id AND c.user_id = sqlc.arg(user_id) AND c.removed_at IS NULL
LEFT JOIN org_roles cr ON cr.id = c.role_id
WHERE p.id = sqlc.arg(project_id);

-- name: GetOrgAccess :one
-- An organization and the user's role in it (0 when they are not a member)
SELECT
  o.id AS org_id,
  o.name,
  o.is_personal,
  o.created_by_id,
  COALESCE(r.id, 0)::int AS role_id,
  COALESCE(r.name, '')::text AS role_name,
  COALESCE(r.is_owner, FALSE)::boolean AS is_owner
FROM orgs o
LEFT JOIN org_members m ON m.org_id = o.id AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL
LEFT JOIN org_roles r ON r.id = m.role_id
WHERE o.id = sqlc.arg(org_id);

-- name: ListRolePermissions :many
SELECT DISTINCT permission FROM org_role_permissions
WHERE role_id = ANY(sqlc.arg(role_ids)::int[]);

-- name: ListVisibleProjectIDs :many
-- Projects a user can see: public ones, and those where their role in the
-- organization or as a collaborator grants project.view
SELECT p.id FROM projects p
WHERE COALESCE(p.is_public, TRUE)
   OR EXISTS (
     SELECT 1 FROM org_members m
     INNER JOIN org_roles r ON r.id = m.role_id
     WHERE m.org_id = p.org_id AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL
       AND (r.is_owner OR EXISTS (
       SELECT 1 FROM org_role_permissions rp WHERE rp.role_id = r.id AND rp.permission = 'project.view'
     ))
   )
   OR EXISTS (
     SELECT 1 FROM project_collaborators c
     INNER JOIN org_roles r ON r.id = c.role_id
     WHERE c.project_id = p.id AND c.user_id = sqlc.arg(user_id) AND c.removed_at IS NULL
       AND (r.is_owner OR EXISTS (
       SELECT 1 FROM org_role_permissions rp WHERE rp.role_id = r.id AND rp.permission = 'project.view'
     ))
   );

-- name: HasProjectAccessGrant :one
-- Whether the user is a member of the project's organization or a collaborator on it
SELECT (EXISTS (
  SELECT 1 FROM projects p
  INNER JOIN org_members m ON m.org_id = p.org_id AND m.removed_at IS NULL
  WHERE p.id = sqlc.arg(project_id) AND m.user_id = sqlc.arg(user_id)
) OR EXISTS (
  SELECT 1 FROM project_collaborators c
  WHERE c.project_id = sqlc.arg(project_id) AND c.user_id = sqlc.arg(user_id) AND c.removed_at IS NULL
))::boolean;

-- ---- Organizations ------------------------------------------------------------

-- name: CreateOrgWithKind :one
INSERT INTO orgs (name, address, country, github_url, website_url, created_by_id, is_personal, created_at, updated_at)
VALUES (sqlc.arg(name), sqlc.narg(address), sqlc.narg(country), sqlc.narg(github_url), sqlc.narg(website_url),
        sqlc.arg(created_by_id), sqlc.arg(is_personal), NOW(), NOW())
RETURNING id;

-- name: GetPersonalOrgID :one
SELECT id FROM orgs WHERE is_personal AND created_by_id = $1;

-- name: ListOrgsForUser :many
-- The organizations a user belongs to, with their role, personal one first
SELECT o.id, o.name, o.address, o.country, o.github_url, o.website_url, o.created_by_id,
       o.created_at, o.updated_at, o.is_personal,
       r.id AS role_id, r.name AS role_name,
       (SELECT COUNT(*) FROM org_members mm WHERE mm.org_id = o.id AND mm.removed_at IS NULL) AS member_count,
       (SELECT COUNT(*) FROM projects p WHERE p.org_id = o.id) AS project_count
FROM orgs o
INNER JOIN org_members m ON m.org_id = o.id AND m.user_id = $1 AND m.removed_at IS NULL
INNER JOIN org_roles r ON r.id = m.role_id
ORDER BY o.is_personal DESC, o.name;

-- name: ListAllOrgsWithCounts :many
SELECT o.id, o.name, o.address, o.country, o.github_url, o.website_url, o.created_by_id,
       o.created_at, o.updated_at, o.is_personal,
       COALESCE(r.id, 0)::int AS role_id, COALESCE(r.name, '')::text AS role_name,
       (SELECT COUNT(*) FROM org_members mm WHERE mm.org_id = o.id AND mm.removed_at IS NULL) AS member_count,
       (SELECT COUNT(*) FROM projects p WHERE p.org_id = o.id) AS project_count
FROM orgs o
LEFT JOIN org_members m ON m.org_id = o.id AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL
LEFT JOIN org_roles r ON r.id = m.role_id
ORDER BY o.is_personal DESC, o.name;

-- name: GetOrgDetails :one
SELECT o.id, o.name, o.address, o.country, o.github_url, o.website_url, o.created_by_id,
       o.created_at, o.updated_at, o.is_personal,
       (SELECT COUNT(*) FROM org_members mm WHERE mm.org_id = o.id AND mm.removed_at IS NULL) AS member_count,
       (SELECT COUNT(*) FROM projects p WHERE p.org_id = o.id) AS project_count
FROM orgs o
WHERE o.id = $1;

-- name: CountOrgProjects :one
SELECT COUNT(*) FROM projects WHERE org_id = $1;

-- name: ListOrgProjects :many
SELECT * FROM projects WHERE org_id = $1 ORDER BY title;

-- ---- Roles --------------------------------------------------------------------

-- name: CreateOrgRole :one
INSERT INTO org_roles (org_id, key, name, description, is_predefined, is_owner, created_at, updated_at)
VALUES (sqlc.arg(org_id), sqlc.arg(key), sqlc.arg(name), sqlc.arg(description), sqlc.arg(is_predefined), sqlc.arg(is_owner), NOW(), NOW())
RETURNING *;

-- name: AddOrgRolePermissions :exec
INSERT INTO org_role_permissions (role_id, permission)
SELECT sqlc.arg(role_id)::int, UNNEST(sqlc.arg(permissions)::text[])
ON CONFLICT DO NOTHING;

-- name: ClearOrgRolePermissions :exec
DELETE FROM org_role_permissions WHERE role_id = $1;

-- name: UpdateOrgRole :execrows
UPDATE org_roles SET name = sqlc.arg(name), description = sqlc.arg(description), updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: DeleteOrgRole :execrows
DELETE FROM org_roles WHERE id = $1;

-- name: GetOrgRole :one
SELECT * FROM org_roles WHERE id = $1;

-- name: GetOrgRoleByKey :one
SELECT * FROM org_roles WHERE org_id = $1 AND key = $2;

-- name: ListOrgRoles :many
SELECT r.id, r.org_id, r.key, r.name, r.description, r.is_predefined, r.is_owner, r.created_at, r.updated_at,
  COALESCE(ARRAY(SELECT rp.permission FROM org_role_permissions rp WHERE rp.role_id = r.id ORDER BY rp.permission), '{}')::text[] AS permissions,
  (SELECT COUNT(*) FROM org_members m WHERE m.role_id = r.id AND m.removed_at IS NULL) AS member_count,
  (SELECT COUNT(*) FROM project_collaborators c WHERE c.role_id = r.id AND c.removed_at IS NULL) AS collaborator_count
FROM org_roles r
WHERE r.org_id = $1
ORDER BY r.is_owner DESC, r.is_predefined DESC, r.name;

-- name: CountRoleAssignments :one
SELECT (
  (SELECT COUNT(*) FROM org_members m WHERE m.role_id = sqlc.arg(role_id) AND m.removed_at IS NULL)
  + (SELECT COUNT(*) FROM project_collaborators c WHERE c.role_id = sqlc.arg(role_id) AND c.removed_at IS NULL)
)::bigint;

-- ---- Organization members -------------------------------------------------------

-- name: ListOrgMembers :many
SELECT
  m.id, m.org_id, m.user_id, m.role_id, m.created_at, m.updated_at,
  r.name AS role_name, r.is_owner,
  COALESCE(u.display_name, '')::text AS display_name,
  u.email,
  (u.deleted_at IS NOT NULL)::boolean AS user_deleted
FROM org_members m
INNER JOIN org_roles r ON r.id = m.role_id
INNER JOIN users u ON u.id = m.user_id
WHERE m.org_id = $1 AND m.removed_at IS NULL
ORDER BY r.is_owner DESC, u.display_name;

-- name: GetActiveOrgMember :one
SELECT m.id, m.org_id, m.user_id, m.role_id, r.is_owner, r.name AS role_name
FROM org_members m
INNER JOIN org_roles r ON r.id = m.role_id
WHERE m.org_id = $1 AND m.user_id = $2 AND m.removed_at IS NULL;

-- name: AddOrgMember :one
INSERT INTO org_members (org_id, user_id, role_id, added_by_id, created_at, updated_at)
VALUES (sqlc.arg(org_id), sqlc.arg(user_id), sqlc.arg(role_id), sqlc.narg(added_by_id), NOW(), NOW())
RETURNING id;

-- name: UpdateOrgMemberRole :execrows
UPDATE org_members SET role_id = sqlc.arg(role_id), updated_at = NOW()
WHERE org_id = sqlc.arg(org_id) AND user_id = sqlc.arg(user_id) AND removed_at IS NULL;

-- name: RemoveOrgMember :execrows
UPDATE org_members SET removed_at = NOW(), updated_at = NOW()
WHERE org_id = $1 AND user_id = $2 AND removed_at IS NULL;

-- name: CountOrgOwners :one
SELECT COUNT(*) FROM org_members m
INNER JOIN org_roles r ON r.id = m.role_id
WHERE m.org_id = $1 AND r.is_owner AND m.removed_at IS NULL;

-- name: ListOrgMembershipsForUser :many
SELECT m.org_id, r.name AS role_name, r.is_owner, o.is_personal, o.name AS org_name
FROM org_members m
INNER JOIN org_roles r ON r.id = m.role_id
INNER JOIN orgs o ON o.id = m.org_id
WHERE m.user_id = $1 AND m.removed_at IS NULL;

-- ---- Project collaborators -------------------------------------------------------

-- name: ListProjectCollaborators :many
SELECT
  c.id, c.project_id, c.user_id, c.role_id, c.added_by_id, c.created_at, c.updated_at,
  r.name AS role_name,
  COALESCE(u.display_name, '')::text AS display_name,
  u.email,
  (u.deleted_at IS NOT NULL)::boolean AS user_deleted
FROM project_collaborators c
INNER JOIN org_roles r ON r.id = c.role_id
INNER JOIN users u ON u.id = c.user_id
WHERE c.project_id = $1 AND c.removed_at IS NULL
ORDER BY u.display_name;

-- name: GetActiveProjectCollaborator :one
SELECT * FROM project_collaborators
WHERE project_id = $1 AND user_id = $2 AND removed_at IS NULL;

-- name: AddProjectCollaborator :one
INSERT INTO project_collaborators (project_id, user_id, role_id, added_by_id, created_at, updated_at)
VALUES (sqlc.arg(project_id), sqlc.arg(user_id), sqlc.arg(role_id), sqlc.narg(added_by_id), NOW(), NOW())
RETURNING id;

-- name: UpdateProjectCollaboratorRole :execrows
UPDATE project_collaborators SET role_id = sqlc.arg(role_id), updated_at = NOW()
WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id) AND removed_at IS NULL;

-- name: RemoveProjectCollaborator :execrows
UPDATE project_collaborators SET removed_at = NOW(), updated_at = NOW()
WHERE project_id = $1 AND user_id = $2 AND removed_at IS NULL;

-- name: RemoveAllProjectCollaborators :many
-- Ends every collaboration on a project, e.g. when it moves to another
-- organization, whose roles differ
UPDATE project_collaborators SET removed_at = NOW(), updated_at = NOW()
WHERE project_id = $1 AND removed_at IS NULL
RETURNING user_id;

-- name: ListCollaborationsForUser :many
SELECT project_id FROM project_collaborators
WHERE user_id = $1 AND removed_at IS NULL;

-- name: DeactivateProjectTestersWithoutAccess :exec
-- A tester must have access to the project, so testers who lost it (as an
-- organization member and as a collaborator) stop being testers. Rows are kept for history.
UPDATE project_testers pt SET is_active = FALSE, updated_at = NOW()
FROM projects p
WHERE p.id = pt.project_id AND pt.project_id = $1 AND pt.is_active
  AND NOT EXISTS (
    SELECT 1 FROM org_members m
    WHERE m.org_id = p.org_id AND m.user_id = pt.user_id AND m.removed_at IS NULL
  )
  AND NOT EXISTS (
    SELECT 1 FROM project_collaborators c
    WHERE c.project_id = pt.project_id AND c.user_id = pt.user_id AND c.removed_at IS NULL
  );

-- name: DeactivateOrgTestersWithoutAccess :exec
UPDATE project_testers pt SET is_active = FALSE, updated_at = NOW()
FROM projects p
WHERE p.id = pt.project_id AND p.org_id = $1 AND pt.is_active
  AND NOT EXISTS (
    SELECT 1 FROM org_members m
    WHERE m.org_id = p.org_id AND m.user_id = pt.user_id AND m.removed_at IS NULL
  )
  AND NOT EXISTS (
    SELECT 1 FROM project_collaborators c
    WHERE c.project_id = pt.project_id AND c.user_id = pt.user_id AND c.removed_at IS NULL
  );

-- name: DeactivateUserTesters :exec
UPDATE project_testers SET is_active = FALSE, updated_at = NOW()
WHERE user_id = $1 AND is_active;

-- name: SetProjectVisibility :execrows
UPDATE projects SET is_public = sqlc.arg(is_public), updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: SetProjectOrg :execrows
UPDATE projects SET org_id = sqlc.arg(org_id), updated_at = NOW()
WHERE id = sqlc.arg(id);

-- ---- Audit -------------------------------------------------------------------------

-- name: InsertAccessAudit :exec
INSERT INTO access_audit (
  org_id, project_id, actor_user_id, target_user_id, action, old_value, new_value, reason, created_at
) VALUES (
  sqlc.narg(org_id), sqlc.narg(project_id), sqlc.narg(actor_user_id), sqlc.narg(target_user_id), sqlc.arg(action),
  sqlc.narg(old_value), sqlc.narg(new_value), sqlc.narg(reason), NOW()
);

-- name: ListProjectAccessAudit :many
SELECT
  a.id, a.org_id, a.project_id, a.actor_user_id, a.target_user_id, a.action,
  a.old_value, a.new_value, a.reason, a.created_at,
  COALESCE(actor.display_name, '')::text AS actor_name,
  COALESCE(target.display_name, '')::text AS target_name
FROM access_audit a
LEFT JOIN users actor ON actor.id = a.actor_user_id
LEFT JOIN users target ON target.id = a.target_user_id
WHERE a.project_id = $1
ORDER BY a.created_at DESC, a.id DESC
LIMIT $2 OFFSET $3;

-- name: CountProjectAccessAudit :one
SELECT COUNT(*) FROM access_audit WHERE project_id = $1;

-- name: ListOrgAccessAudit :many
SELECT
  a.id, a.org_id, a.project_id, a.actor_user_id, a.target_user_id, a.action,
  a.old_value, a.new_value, a.reason, a.created_at,
  COALESCE(actor.display_name, '')::text AS actor_name,
  COALESCE(target.display_name, '')::text AS target_name
FROM access_audit a
LEFT JOIN users actor ON actor.id = a.actor_user_id
LEFT JOIN users target ON target.id = a.target_user_id
WHERE a.org_id = $1 AND a.project_id IS NULL
ORDER BY a.created_at DESC, a.id DESC
LIMIT $2 OFFSET $3;

-- name: CountOrgAccessAudit :one
SELECT COUNT(*) FROM access_audit WHERE org_id = $1 AND project_id IS NULL;

-- ---- Account deletion -------------------------------------------------------------

-- name: ListPersonalProjectsForDeletion :many
-- Projects in a user's personal organization, with how many collaborators each has
SELECT p.id, p.title,
  (SELECT COUNT(*) FROM project_collaborators c WHERE c.project_id = p.id AND c.removed_at IS NULL) AS collaborator_count
FROM projects p
INNER JOIN orgs o ON o.id = p.org_id
WHERE o.is_personal AND o.created_by_id = $1
ORDER BY p.title;

-- name: ListOrgsWhereLastOwner :many
-- Organizations where the user is the only owner: team ones, and their
-- personal one once it has other members
SELECT o.id, o.name,
  (SELECT COUNT(*) FROM org_members mm WHERE mm.org_id = o.id AND mm.removed_at IS NULL AND mm.user_id <> sqlc.arg(user_id)) AS other_member_count
FROM orgs o
INNER JOIN org_members m ON m.org_id = o.id AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL
INNER JOIN org_roles r ON r.id = m.role_id AND r.is_owner
WHERE (NOT o.is_personal OR EXISTS (
    SELECT 1 FROM org_members pm
    WHERE pm.org_id = o.id AND pm.user_id <> sqlc.arg(user_id) AND pm.removed_at IS NULL
  ))
  AND NOT EXISTS (
    SELECT 1 FROM org_members om
    INNER JOIN org_roles orr ON orr.id = om.role_id AND orr.is_owner
    WHERE om.org_id = o.id AND om.user_id <> sqlc.arg(user_id) AND om.removed_at IS NULL
  )
ORDER BY o.name;

-- name: ProjectIDForTestCase :one
SELECT COALESCE(project_id, 0)::int FROM test_cases WHERE id = $1;

-- name: ProjectIDForTestPlan :one
SELECT project_id FROM test_plans WHERE id = $1;

-- name: ProjectIDForTestRun :one
SELECT project_id FROM test_runs WHERE id = $1;

-- name: ProjectIDForTestRunResult :one
SELECT tr.project_id FROM test_run_results r
INNER JOIN test_runs tr ON tr.id = r.test_run_id
WHERE r.id = $1;

-- name: ProjectIDForModule :one
SELECT project_id FROM modules WHERE id = $1;

-- name: ProjectIDForPage :one
SELECT project_id FROM pages WHERE id = $1;

-- name: ProjectIDForEnvironment :one
SELECT COALESCE(project_id, 0)::int FROM environments WHERE id = $1;

-- name: ProjectIDForReport :one
SELECT project_id FROM reports WHERE id = $1;

-- name: ProjectIDForDocument :one
SELECT project_id::int FROM project_documents WHERE id = $1;

-- name: UpdateTesterRoleInProject :execrows
UPDATE project_testers SET role = sqlc.arg(role), updated_at = NOW()
WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id) AND is_active;

-- name: DeleteTesterFromProject :execrows
DELETE FROM project_testers WHERE project_id = $1 AND user_id = $2;
