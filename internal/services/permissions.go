package services

import "slices"

// Permission is something a role allows. The keys match the permissions
// table, which the 20261203100000 migration seeds; a test checks they agree.
type Permission string

// Organization permissions
const (
	PermOrgUpdate        Permission = "org.update"
	PermOrgDelete        Permission = "org.delete"
	PermOrgManageMembers Permission = "org.manage_members"
	PermOrgManageRoles   Permission = "org.manage_roles"
	PermProjectCreate    Permission = "project.create"
)

// Project permissions. A role grants them on every project of its
// organization, or on one project when given to a collaborator.
const (
	PermProjectView         Permission = "project.view"
	PermProjectUpdate       Permission = "project.update"
	PermProjectDelete       Permission = "project.delete"
	PermProjectManageAccess Permission = "project.manage_access"
	PermProjectTransfer     Permission = "project.transfer"
	PermTestCaseCreate      Permission = "test_case.create"
	PermTestCaseUpdate      Permission = "test_case.update"
	PermTestCaseDelete      Permission = "test_case.delete"
	PermTestPlanCreate      Permission = "test_plan.create"
	PermTestPlanUpdate      Permission = "test_plan.update"
	PermTestPlanDelete      Permission = "test_plan.delete"
	PermTestRunExecute      Permission = "test_run.execute"
	PermTestRunDelete       Permission = "test_run.delete"
	PermCommentCreate       Permission = "comment.create"
	PermCommentModerate     Permission = "comment.moderate"
	PermModuleManage        Permission = "module.manage"
	PermModuleDelete        Permission = "module.delete"
	PermEnvironmentManage   Permission = "environment.manage"
	PermEnvironmentDelete   Permission = "environment.delete"
	PermReportCreate        Permission = "report.create"
	PermReportDelete        Permission = "report.delete"
	PermDocumentCreate      Permission = "document.create"
	PermDocumentDelete      Permission = "document.delete"
	PermTesterManage        Permission = "tester.manage"
	PermTesterRemove        Permission = "tester.remove"
)

// AllPermissions lists every permission, which owners and super admins have.
var AllPermissions = []Permission{
	PermOrgUpdate, PermOrgDelete, PermOrgManageMembers, PermOrgManageRoles, PermProjectCreate,
	PermProjectView, PermProjectUpdate, PermProjectDelete, PermProjectManageAccess, PermProjectTransfer,
	PermTestCaseCreate, PermTestCaseUpdate, PermTestCaseDelete,
	PermTestPlanCreate, PermTestPlanUpdate, PermTestPlanDelete,
	PermTestRunExecute, PermTestRunDelete,
	PermCommentCreate, PermCommentModerate,
	PermModuleManage, PermModuleDelete,
	PermEnvironmentManage, PermEnvironmentDelete,
	PermReportCreate, PermReportDelete,
	PermDocumentCreate, PermDocumentDelete,
	PermTesterManage, PermTesterRemove,
}

func IsPermission(key string) bool {
	return slices.Contains(AllPermissions, Permission(key))
}

// Keys of the predefined roles every organization starts with
const (
	RoleKeyOwner  = "owner"
	RoleKeyAdmin  = "admin"
	RoleKeyEditor = "editor"
	RoleKeyViewer = "viewer"
)

type predefinedRole struct {
	key, name, description string
	// nil for the owner, which has every permission
	permissions []Permission
}

// predefinedRoles are seeded into every organization, the same as the
// 20261203100000 migration seeds existing ones.
var predefinedRoles = []predefinedRole{
	{RoleKeyOwner, "Owner", "Full control of the organization and all its projects", nil},
	{RoleKeyAdmin, "Admin", "Everything except deleting the organization", withoutPermission(AllPermissions, PermOrgDelete)},
	{RoleKeyEditor, "Editor", "Creates and changes test cases, plans and runs; nothing destructive", []Permission{
		PermProjectCreate, PermProjectView,
		PermTestCaseCreate, PermTestCaseUpdate,
		PermTestPlanCreate, PermTestPlanUpdate,
		PermTestRunExecute, PermCommentCreate,
		PermModuleManage, PermEnvironmentManage,
		PermReportCreate, PermDocumentCreate,
		PermTesterManage,
	}},
	{RoleKeyViewer, "Viewer", "Can view projects and their results", []Permission{PermProjectView}},
}

func withoutPermission(perms []Permission, drop Permission) []Permission {
	out := make([]Permission, 0, len(perms))
	for _, p := range perms {
		if p != drop {
			out = append(out, p)
		}
	}
	return out
}

func permissionStrings(perms []Permission) []string {
	out := make([]string, len(perms))
	for i, p := range perms {
		out[i] = string(p)
	}
	return out
}
