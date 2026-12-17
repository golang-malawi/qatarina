package api

import (
	"fmt"
	"io/fs"
	"net/http"

	"github.com/gofiber/fiber/v2/middleware/filesystem"
	_ "github.com/golang-malawi/qatarina/docs"
	apiv1 "github.com/golang-malawi/qatarina/internal/api/v1"
	"github.com/golang-malawi/qatarina/internal/graphqlapi"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/swagger"
	"github.com/golang-malawi/qatarina/ui"
)

func (api *API) routes() {
	router := api.app

	router.Get("/healthz", api.getSystemHealthz)
	router.Get("/metrics", api.getSystemMetrics)
	router.Get("/system/info", api.getSystemInfo)
	router.Get("/swagger/*", swagger.New())

	router.Post("/v1/auth/login", apiv1.AuthLogin(api.AuthService))
	router.Post("/v1/auth/refresh-tokens", apiv1.AuthRefreshToken(api.AuthService))

	if api.Config.Auth.SignupEnabled {
		router.Post("/v1/auth/signup", apiv1.Signup(api.AuthService))
	}

	authenticationMiddleware := RequireAuthentication([]byte(api.Config.Auth.JwtSecretKey), api.UserService, api.logger)

	// Access control (discussion #464). Every project belongs to an
	// organization, and people get permissions from their role there or from
	// their role as a collaborator on the project. Every route that touches a
	// project's data names the permission it needs. The references say where
	// the request names the project or the thing in it; every one named must
	// pass. See docs/access-control.md.
	const view = services.PermProjectView
	can := api.requireProject
	project := inPath(services.ResourceProject, "projectID")
	testCase := inPath(services.ResourceTestCase, "testCaseID")
	testPlan := inPath(services.ResourceTestPlan, "testPlanID")
	testRun := inPath(services.ResourceTestRun, "testRunID")
	module := inPath(services.ResourceModule, "moduleID")
	page := inPath(services.ResourcePage, "pageID")
	projectInBody := inBody(services.ResourceProject, "project_id")

	authV1 := router.Group("/v1/auth", authenticationMiddleware)
	{
		authV1.Post("/change-password", apiv1.ChangePassword(api.AuthService, api.logger))
		authV1.Post("/reset-password", apiv1.ResetPassword(api.AuthService, api.logger))
	}

	router.Get("/v1/link-preview", authenticationMiddleware, apiv1.GetLinkPreview(api.LinkPreviewService, api.logger))

	usersV1 := router.Group("/v1/users", authenticationMiddleware)
	{
		usersV1.Get("", apiv1.ListUsers(api.UserService, api.logger))
		usersV1.Post("", apiv1.CreateUser(api.UserService, api.logger))
		usersV1.Get("/query", apiv1.SearchUsers(api.UserService, api.logger))
		usersV1.Get("/:userID", apiv1.GetOneUser(api.UserService, api.logger))
		usersV1.Post("/:userID", apiv1.UpdateUser(api.UserService, api.logger))
		usersV1.Post("/invite/:email", apiv1.InviteUser(api.UserService))
		usersV1.Get("/:userID/deletion-check", apiv1.GetAccountDeletionCheck(api.AccessService, api.UserService, api.logger))
		usersV1.Delete("/:userID", apiv1.DeleteUser(api.AccessService, api.logger))
	}

	projectsV1 := router.Group("/v1/projects", authenticationMiddleware)
	{
		projectsV1.Get("", apiv1.ListProjects(api.ProjectsService, api.AccessService))
		// Creating a project needs project.create in its organization, which the
		// service checks; without an organization it goes in the personal one
		projectsV1.Post("", apiv1.CreateProject(api.ProjectsService, api.TestPlansService, &api.Config.Platform, api.logger))
		projectsV1.Get("/query", apiv1.SearchProjects(api.ProjectsService, api.AccessService, api.logger))
		projectsV1.Get("/:projectID/test-cases", can(view, project), apiv1.GetProjectTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-plans", can(view, project), apiv1.GetProjectTestPlans(api.TestPlansService, api.logger))
		projectsV1.Get("/:projectID/test-runs", can(view, project), apiv1.GetProjectTestRuns(api.TestRunsService, api.logger))
		projectsV1.Get("/:projectID/testers", can(view, project), apiv1.GetProjectTesters(api.ProjectsService, api.TesterService, api.logger))
		projectsV1.Post("/:projectID/testers/assign", can(services.PermTesterManage, project), apiv1.AssignTesters(api.TesterService, api.logger))
		projectsV1.Post("/:projectID/testers/:userID/role", can(services.PermTesterManage, project), apiv1.UpdateProjectTesterRole(api.TesterService, api.logger))
		projectsV1.Delete("/:projectID/testers/:userID", can(services.PermTesterRemove, project), apiv1.RemoveProjectTester(api.TesterService, api.logger))
		projectsV1.Get("/:projectID", can(view, project), apiv1.GetOneProject(api.ProjectsService))
		projectsV1.Post("/:projectID", can(services.PermProjectUpdate, project), apiv1.UpdateProject(api.ProjectsService, api.logger))
		projectsV1.Delete("/:projectID", can(services.PermProjectDelete, project), apiv1.DeleteProject(api.ProjectsService, api.logger))
		projectsV1.Get("/:projectID/modules", can(view, project), apiv1.GetProjectModules(api.ModuleService, api.logger))
		projectsV1.Get("/:projectID/test-cases/closed", can(view, project), apiv1.ListClosedTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-cases/failing", can(view, project), apiv1.ListFailingTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-cases/scheduled", can(view, project), apiv1.ListScheduledTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-cases/blocked", can(view, project), apiv1.ListBlockedTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/environments", can(view, project), apiv1.ListEnvironments(api.EnvironmentService, api.logger))
		projectsV1.Post("/:projectID/environments", can(services.PermEnvironmentManage, project), apiv1.CreateEnvironment(api.EnvironmentService, api.logger))
		projectsV1.Post("/:projectID/environments/:environmentID", can(services.PermEnvironmentManage, project, inPath(services.ResourceEnvironment, "environmentID")), apiv1.UpdateEnvironment(api.EnvironmentService, api.logger))
		projectsV1.Delete("/:projectID/environments/:environmentID", can(services.PermEnvironmentDelete, project, inPath(services.ResourceEnvironment, "environmentID")), apiv1.DeleteEnvironment(api.EnvironmentService, api.logger))
		projectsV1.Get("/:projectID/test-cases/suggested", can(view, project), apiv1.ListSuggestedTestCases(api.TestCasesService, api.logger))
		projectsV1.Post("/:projectID/archive", can(services.PermProjectUpdate, project), apiv1.ArchiveProject(api.ProjectsService, api.logger))
		projectsV1.Post("/:projectID/unarchive", can(services.PermProjectUpdate, project), apiv1.UnarchiveProject(api.ProjectsService, api.logger))
		projectsV1.Get("/:projectID/test-case-template", can(view, project), apiv1.GetProjectTestCaseTemplate(api.ProjectsService, api.logger))
		projectsV1.Post("/:projectID/test-case-template", can(services.PermProjectUpdate, project), apiv1.AddProjectTestCaseTemplate(api.ProjectsService, api.logger))
		projectsV1.Post("/:projectID/automated-testing", can(services.PermProjectUpdate, project), apiv1.UpdateAutomatedTesting(api.ProjectsService, api.logger))
		projectsV1.Get("/:projectID/summary", can(view, project), apiv1.GetProjectTestCasesSummary(api.TestCasesService, api.logger))

		// Collaborators, visibility and moving between organizations
		projectsV1.Get("/:projectID/access", can(view, project), apiv1.GetMyProjectAccess())
		projectsV1.Get("/:projectID/collaborators", can(view, project), apiv1.ListProjectCollaborators(api.AccessService, api.logger))
		projectsV1.Get("/:projectID/roles", can(view, project), apiv1.ListProjectRoles(api.OrgService, api.logger))
		projectsV1.Post("/:projectID/collaborators", can(services.PermProjectManageAccess, project), apiv1.AddProjectCollaborator(api.AccessService, api.logger))
		projectsV1.Put("/:projectID/collaborators/:userID", can(services.PermProjectManageAccess, project), apiv1.UpdateProjectCollaboratorRole(api.AccessService, api.logger))
		// project.manage_access removes anyone; collaborators may remove themselves, which the service checks
		projectsV1.Delete("/:projectID/collaborators/:userID", can(view, project), apiv1.RemoveProjectCollaborator(api.AccessService, api.logger))
		projectsV1.Post("/:projectID/visibility", can(services.PermProjectManageAccess, project), apiv1.UpdateProjectVisibility(api.AccessService, api.logger))
		// The new organization's project.create is checked by the service
		projectsV1.Post("/:projectID/transfer", can(services.PermProjectTransfer, project), apiv1.TransferProject(api.AccessService, api.logger))
		projectsV1.Get("/:projectID/access-audit", can(services.PermProjectManageAccess, project), apiv1.ListProjectAccessAudit(api.AccessService, api.logger))
	}

	modulesV1 := router.Group("/v1/modules", authenticationMiddleware)
	{
		modulesV1.Post("", can(services.PermModuleManage, projectInBody), apiv1.CreateModule(api.ModuleService, api.logger))
		modulesV1.Get("/:moduleID", can(view, module), apiv1.GetOneModule(api.ModuleService, api.logger))
		modulesV1.Get("", apiv1.GetAllModules(api.ModuleService, api.AccessService, api.logger))
		modulesV1.Post("/:moduleID", can(services.PermModuleManage, module, inBody(services.ResourceModule, "parent_module_id").orSkip()), apiv1.UpdateModule(api.ModuleService, api.logger))
		modulesV1.Delete("/:moduleID", can(services.PermModuleDelete, module), apiv1.DeleteModule(api.ModuleService, api.logger))
		modulesV1.Post("/:moduleID/freeze", can(services.PermModuleManage, module), apiv1.FreezeModule(api.ModuleService, api.logger))
		modulesV1.Post("/:moduleID/unfreeze", can(services.PermModuleManage, module), apiv1.UnfreezeModule(api.ModuleService, api.logger))

	}

	pagesV1 := router.Group("/v1/pages", authenticationMiddleware)
	{
		pagesV1.Post("", can(services.PermModuleManage, inBody(services.ResourceProject, "projectId")), apiv1.CreatePage(api.PageService, api.logger))
		pagesV1.Get("/:pageID", can(view, page), apiv1.GetOnePage(api.PageService, api.logger))
		pagesV1.Get("", apiv1.GetAllPages(api.PageService, api.AccessService, api.logger))
		// The update handler reads the page from the body, so both are checked
		pagesV1.Post("/:pageID", can(services.PermModuleManage, page, inBody(services.ResourcePage, "id").orSkip(), inBody(services.ResourceProject, "projectId").orSkip()), apiv1.UpdatePage(api.PageService, api.logger))
		pagesV1.Delete("/:pageID", can(services.PermModuleDelete, page), apiv1.DeletePage(api.PageService, api.logger))
	}

	meV1 := router.Group("/v1/me", authenticationMiddleware)
	{
		meV1.Get("/test-cases/inbox", apiv1.ListAssignedTestCases(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/unseen-count", apiv1.GetInboxUnseenCount(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/filter-options", apiv1.GetInboxFilterOptions(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/:testCaseID/navigation", apiv1.GetInboxNavigation(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/:testCaseID", can(view, testCase), apiv1.GetAssignedTestCase(api.TestCasesService, api.logger))
		meV1.Post("/test-cases/inbox/:testCaseID/view", apiv1.MarkInboxTestCaseViewed(api.TestCasesService, api.logger))
		meV1.Post("/test-cases/inbox/:testCaseID/unread", apiv1.MarkInboxTestCaseUnread(api.TestCasesService, api.logger))
		meV1.Get("/test-cases/summary", apiv1.GetExecutionSummary(api.TestCasesService, api.logger))
	}

	testCasesV1 := router.Group("/v1/test-cases", authenticationMiddleware)
	{
		testCasesV1.Get("", apiv1.ListTestCases(api.TestCasesService, api.AccessService, api.logger))
		testCasesV1.Post("", can(services.PermTestCaseCreate, projectInBody), apiv1.CreateTestCase(api.TestCasesService, api.ProjectsService, api.logger, api.Config))
		testCasesV1.Post("/validate-script", apiv1.ValidateTestCaseScript(api.logger, api.Config))
		testCasesV1.Post("/import-file", can(services.PermTestCaseCreate, inBody(services.ResourceProject, "projectID")), apiv1.ImportTestCasesFromFile(api.TestCasesService, api.TestCaseImportService, api.logger))
		testCasesV1.Post("/export-file", can(view, inBody(services.ResourceProject, "selection.project_id").orSkip()), apiv1.ExportFileFromTestCases(api.TestCasesService, api.logger))
		testCasesV1.Post("/bulk", can(services.PermTestCaseCreate, projectInBody), apiv1.BulkCreateTestCases(api.TestCasesService, api.logger))
		testCasesV1.Post("/bulk-delete", can(services.PermTestCaseDelete, inBody(services.ResourceProject, "selection.project_id")), apiv1.BulkDeleteTestCases(api.TestCasesService, api.logger))
		// Moving test cases changes the source project and creates in the target one
		testCasesV1.Post("/bulk-transfer", can(services.PermTestCaseUpdate, inBody(services.ResourceProject, "selection.project_id")), can(services.PermTestCaseCreate, inBody(services.ResourceProject, "target_project_id")), apiv1.BulkTransferTestCases(api.TestCasesService, api.logger))
		testCasesV1.Post("/selection-drafts", can(view, inBody(services.ResourceProject, "selection.project_id")), apiv1.ListSelectionDrafts(api.TestCasesService, api.logger))
		testCasesV1.Get("/query", apiv1.SearchTestCases(api.TestCasesService, api.AccessService))
		testCasesV1.Post("/github-import", can(services.PermTestCaseCreate, projectInBody), apiv1.ImportIssuesFromGitHubAsTestCases(api.ProjectsService, api.TestCasesService, api.logger))
		testCasesV1.Post("/suggest", can(services.PermTestCaseCreate, projectInBody), apiv1.SuggestTestCase(api.TestCasesService, api.logger))
		testCasesV1.Get("/:testCaseID", can(view, testCase), apiv1.GetOneTestCase(api.TestCasesService))
		// The update handler reads the test case and project from the body, so they are checked too
		testCasesV1.Post("/:testCaseID", can(services.PermTestCaseUpdate, testCase, inBody(services.ResourceTestCase, "id").orSkip(), projectInBody.orSkip()), apiv1.UpdateTestCase(api.TestCasesService, api.ProjectsService, api.logger, api.Config))
		testCasesV1.Delete("/:testCaseID", can(services.PermTestCaseDelete, testCase), apiv1.DeleteTestCase(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/mark-draft", can(services.PermTestCaseUpdate, testCase), apiv1.MarkTestCaseAsDraft(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/unmark-draft", can(services.PermTestCaseUpdate, testCase), apiv1.UnMarkTestCaseAsDraft(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/accept", can(services.PermTestCaseUpdate, testCase), apiv1.AcceptSuggestedTestCase(api.TestCasesService, api.logger))
		testCasesV1.Delete("/:testCaseID/reject", can(services.PermTestCaseUpdate, testCase), apiv1.RejectSuggestedTestCase(api.TestCasesService, api.logger))
		testCasesV1.Post("/:test_case_id/execute", can(services.PermTestRunExecute, inPath(services.ResourceTestCase, "test_case_id"), inBody(services.ResourceTestPlan, "test_plan_id").orSkip()), apiv1.ExecuteTestCase(api.TestCasesService, api.TestRunsService, api.logger, api.Config))
		testCasesV1.Post("/:testCaseID/branch", can(services.PermTestCaseCreate, testCase), apiv1.BranchTestCase(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/transfer", can(services.PermTestCaseUpdate, testCase), can(services.PermTestCaseCreate, inBody(services.ResourceProject, "target_project_id")), apiv1.TransferTestCase(api.TestCasesService, api.logger))
		testCasesV1.Get("/:testCaseID/relations", can(view, testCase), apiv1.ListTestCaseRelations(api.TestCaseRelationService, api.logger))
		testCasesV1.Post("/:testCaseID/relations", can(services.PermTestCaseUpdate, testCase), can(view, inBody(services.ResourceTestCase, "related_test_case_id")), apiv1.CreateTestCaseRelation(api.TestCaseRelationService, api.logger))
		testCasesV1.Delete("/:testCaseID/relations/:relationID", can(services.PermTestCaseUpdate, testCase), apiv1.DeleteTestCaseRelation(api.TestCaseRelationService, api.logger))
	}

	testPlansV1 := router.Group("/v1/test-plans", authenticationMiddleware)
	{
		testPlansV1.Get("", apiv1.ListTestPlans(api.TestPlansService, api.AccessService, api.logger))
		testPlansV1.Post("", can(services.PermTestPlanCreate, projectInBody), apiv1.CreateTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Get("/query", can(view, inQuery(services.ResourceProject, "q")), apiv1.SearchTestPlans(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID", can(view, testPlan), apiv1.GetOneTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID", can(services.PermTestPlanUpdate, testPlan), apiv1.UpdateTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID/test-cases", can(view, testPlan), apiv1.GetTestPlanTestCases(api.TestCasesService, api.logger))
		testPlansV1.Post("/:testPlanID/test-cases", can(services.PermTestPlanUpdate, testPlan, inBody(services.ResourceTestPlan, "test_plan_id").orSkip(), projectInBody.orSkip()), apiv1.AssignTestsToPlan(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID/script-test-cases", can(view, testPlan), apiv1.GetScriptTestPlanTestCases(api.TestCasesService, api.logger))
		testPlansV1.Get("/:testPlanID/test-runs", can(view, testPlan), apiv1.GetTestPlanTestRuns(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID/tester-progress", can(view, testPlan), apiv1.GetTestPlanTesterProgress(api.TestPlansService, api.logger))
		testPlansV1.Delete("/:testPlanID", can(services.PermTestPlanDelete, testPlan), apiv1.DeleteTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/close", can(services.PermTestPlanUpdate, testPlan), apiv1.CloseTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/reopen", can(services.PermTestPlanUpdate, testPlan), apiv1.ReopenTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/environment", can(services.PermTestPlanUpdate, testPlan), apiv1.ChangeEnvironment(api.TestPlansService, api.logger))

		testPlansV1.Post("/:testPlanID/test-cases/batch", can(services.PermTestPlanUpdate, testPlan, inBody(services.ResourceTestPlan, "test_plan_id").orSkip(), projectInBody.orSkip()), apiv1.BatchAssignTestCasesToPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/test-cases/:testCaseID/urgency", can(services.PermTestPlanUpdate, testPlan), apiv1.UpdateTestPlanCaseUrgency(api.TestPlansService, api.logger))

		commentsV1 := testPlansV1.Group("/:testPlanID/comments")
		{
			commentsV1.Get("", can(view, testPlan), apiv1.ListTestPlanComments(api.TestPlansService, api.logger))
			commentsV1.Post("", can(services.PermCommentCreate, testPlan, inBody(services.ResourceTestPlan, "test_plan_id").orSkip()), apiv1.CreateTestPlanComment(api.TestPlansService, api.logger))
			commentsV1.Put("/:commentID", can(services.PermCommentCreate, testPlan), apiv1.UpdateTestPlanComment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Delete("/:commentID", can(services.PermCommentCreate, testPlan), apiv1.DeleteTestPlanComment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Post("/attachments", can(services.PermCommentCreate, testPlan), apiv1.UploadTestPlanCommentAttachment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Get("/attachments/:attachmentID", can(view, testPlan), apiv1.GetTestPlanCommentAttachment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Put("/:commentID/reaction", can(services.PermCommentCreate, testPlan), apiv1.SetTestPlanCommentReaction(api.TestPlansService, api.logger))
			commentsV1.Delete("/:commentID/reaction", can(services.PermCommentCreate, testPlan), apiv1.RemoveTestPlanCommentReaction(api.TestPlansService, api.logger))
			commentsV1.Post("/:commentID/convert", can(services.PermTestCaseCreate, testPlan), apiv1.ConvertCommentToTestCase(api.TestPlansService, api.logger))
		}
	}

	testRunsV1 := router.Group("/v1/test-runs", authenticationMiddleware)
	{
		testRunsV1.Get("", apiv1.ListTestRuns(api.TestRunsService, api.AccessService, api.logger))
		testRunsV1.Post("", can(services.PermTestRunExecute, projectInBody, inBody(services.ResourceTestPlan, "test_plan_id").orSkip(), inBody(services.ResourceTestCase, "test_case_id").orSkip()), apiv1.CreateTestRun(api.TestRunsService, api.logger))
		testRunsV1.Get("/query", can(view, inQuery(services.ResourceProject, "q")), apiv1.SearchTestRuns(api.TestRunsService, api.logger))
		testRunsV1.Post("/bulk/commit", can(services.PermTestRunExecute, inBodyArray(services.ResourceTestRun, "test_results", "test_run_id")), apiv1.CommitBulkTestRun(api.TestRunsService, api.logger))
		testRunsV1.Get("/:testRunID", can(view, testRun), apiv1.GetOneTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID", can(services.PermTestRunExecute, testRun), apiv1.UpdateTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/commit", can(services.PermTestRunExecute, testRun), apiv1.CommitTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/feedback", can(services.PermTestRunExecute, testRun), apiv1.RecordTestRunFeedback(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/execute", can(services.PermTestRunExecute, testRun), apiv1.ExecuteTestRun(api.TestRunsService, api.TestCasesService, api.logger, api.Config))
		testRunsV1.Get("/:testRunID/stream", can(view, testRun), apiv1.StreamTestRunLogs(api.TestRunsService, api.logger))
		testRunsV1.Delete("/:testRunID", can(services.PermTestRunDelete, testRun), apiv1.DeleteTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/close", can(services.PermTestRunExecute, testRun), apiv1.CloseTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:resultID/attachments", can(services.PermTestRunExecute, inPath(services.ResourceTestRunResult, "resultID")), apiv1.UploadAttachment(api.TestRunsService, api.logger))
		testRunsV1.Get("/:resultID/attachments", can(view, inPath(services.ResourceTestRunResult, "resultID")), apiv1.ListAttachments(api.TestRunsService, api.logger))
	}

	testersV1 := router.Group("/v1/testers", authenticationMiddleware)
	{
		testersV1.Get("", apiv1.ListTesters(api.TesterService, api.AccessService, api.logger))
		testersV1.Get("/query", can(view, inQuery(services.ResourceProject, "q")), apiv1.SearchTesters(api.TesterService, api.logger))
		testersV1.Get("/:testerID", apiv1.GetOneTester(api.TesterService, api.AccessService, api.logger))
		testersV1.Post("/invite", can(services.PermTesterManage, projectInBody), apiv1.InviteTester(api.TesterService, api.logger))
		// These act on a user's tester records in every project at once, so
		// only super admins may use them; project admins use the routes under
		// /v1/projects/{projectID}/testers.
		testersV1.Post("/:testerID/update-role", api.requireSuperAdmin(), apiv1.UpdateTesterRole(api.TesterService, api.logger))
		testersV1.Delete("/:testerID", api.requireSuperAdmin(), apiv1.DeleteTester(api.TesterService, api.logger))
	}

	orgsV1 := router.Group("/v1/orgs", authenticationMiddleware)
	{
		// Any signed-in user can create an organization and becomes its owner
		orgsV1.Get("", apiv1.ListOrgs(api.OrgService, api.AccessService, api.logger))
		orgsV1.Post("", apiv1.CreateOrg(api.OrgService, api.logger))
		// Members (and super admins) can see an organization; others get 404
		member := api.requireOrgMember()
		orgsV1.Get("/:orgID", member, apiv1.GetOrg(api.OrgService, api.logger))
		orgsV1.Get("/:orgID/access", member, apiv1.GetMyOrgAccess())
		orgsV1.Put("/:orgID", api.requireOrg(services.PermOrgUpdate), apiv1.UpdateOrg(api.OrgService, api.logger))
		orgsV1.Delete("/:orgID", api.requireOrg(services.PermOrgDelete), apiv1.DeleteOrg(api.OrgService, api.logger))
		orgsV1.Get("/:orgID/projects", member, apiv1.ListOrgProjects(api.OrgService, api.AccessService, api.logger))
		orgsV1.Get("/:orgID/members", member, apiv1.ListOrgMembers(api.OrgService, api.logger))
		orgsV1.Post("/:orgID/members", api.requireOrg(services.PermOrgManageMembers), apiv1.AddOrgMember(api.OrgService, api.logger))
		orgsV1.Put("/:orgID/members/:userID", api.requireOrg(services.PermOrgManageMembers), apiv1.UpdateOrgMemberRole(api.OrgService, api.logger))
		// org.manage_members removes anyone; members may leave, which the service checks
		orgsV1.Delete("/:orgID/members/:userID", member, apiv1.RemoveOrgMember(api.OrgService, api.logger))
		orgsV1.Get("/:orgID/roles", member, apiv1.ListOrgRoles(api.OrgService, api.logger))
		orgsV1.Post("/:orgID/roles", api.requireOrg(services.PermOrgManageRoles), apiv1.CreateOrgRole(api.OrgService, api.logger))
		orgsV1.Put("/:orgID/roles/:roleID", api.requireOrg(services.PermOrgManageRoles), apiv1.UpdateOrgRole(api.OrgService, api.logger))
		orgsV1.Delete("/:orgID/roles/:roleID", api.requireOrg(services.PermOrgManageRoles), apiv1.DeleteOrgRole(api.OrgService, api.logger))
		orgsV1.Get("/:orgID/access-audit", api.requireOrg(services.PermOrgManageMembers), apiv1.ListOrgAccessAudit(api.OrgService, api.logger))
	}

	router.Get("/v1/permissions", authenticationMiddleware, apiv1.ListPermissions(api.AccessService, api.logger))

	settingsApi := router.Group("/v1/settings", authenticationMiddleware)
	{
		settingsApi.Get("", apiv1.GetSettings(api.Config))
		settingsApi.Patch("/:settingKey", apiv1.UpdateSetting(api.Config))
	}

	frontendAssets, err := fs.Sub(ui.FrontendDistFS, "dist")
	if err != nil {
		panic(fmt.Errorf("failed to embed dist directory, cannot start Server. Got %v", err))
	}

	dashboardApi := router.Group("/v1/dashboard", authenticationMiddleware)
	{
		dashboardApi.Get("/summary", apiv1.DashboardSummary(api.DashboardService, api.AccessService, api.logger))
	}

	environmentsV1 := router.Group("/v1/environments", authenticationMiddleware)
	{
		environmentsV1.Get("/:envID", can(view, inPath(services.ResourceEnvironment, "envID")), apiv1.GetEnvironment(api.EnvironmentService, api.logger))
	}

	// Reports and documents are checked against their own project, not only
	// the one in the path, so an ID from another project can't be used here
	report := inPath(services.ResourceReport, "reportID")
	reportsV1 := projectsV1.Group("/:projectID/reports", authenticationMiddleware)
	{
		reportsV1.Get("", can(view, project), apiv1.ListReports(api.ReportService, api.logger))
		reportsV1.Post("", can(services.PermReportCreate, project, projectInBody.orSkip(), inBody(services.ResourceTestPlan, "test_plan_id").orSkip()), apiv1.CreateReport(api.ReportService, api.logger))
		reportsV1.Delete("/:reportID", can(services.PermReportDelete, project, report), apiv1.DeleteReport(api.ReportService, api.logger))
		reportsV1.Get("/:reportID/download", can(view, project, report), apiv1.DownloadReport(api.ReportService, api.logger))
		reportsV1.Get("/:reportID/view", can(view, project, report), apiv1.ViewReport(api.ReportService, api.logger))
	}

	document := inPath(services.ResourceDocument, "documentID")
	documentsV1 := projectsV1.Group("/:projectID/documents")
	{
		documentsV1.Get("", can(view, project), apiv1.ListProjectDocuments(api.DocumentService, api.logger))
		documentsV1.Post("", can(services.PermDocumentCreate, project), apiv1.CreateProjectDocument(api.DocumentService, api.logger))
		documentsV1.Delete("/:documentID", can(services.PermDocumentDelete, project, document), apiv1.DeleteProjectDocument(api.DocumentService, api.logger))
	}
	// Read-only GraphQL API, alongside the REST API. See docs/graphql.md.
	gqlSchema, err := graphqlapi.NewSchema(graphqlapi.Services{
		Projects:  api.ProjectsService,
		TestPlans: api.TestPlansService,
		TestCases: api.TestCasesService,
		TestRuns:  api.TestRunsService,
		Testers:   api.TesterService,
		Access:    api.AccessService,
	}, api.logger)
	if err != nil {
		// The schema is embedded at build time, so this is a programming error.
		panic(fmt.Sprintf("failed to parse GraphQL schema: %v", err))
	}
	router.Post("/graphql", authenticationMiddleware, graphqlapi.Handler(gqlSchema))

	// Serve uploaded files from the configured storage (local or S3)
	router.Get("/uploads/*", authenticationMiddleware, api.requireStoredFileAccess(), api.serveStoredFile)

	// Serves the app at the root path  "/"
	router.Use(filesystem.New(filesystem.Config{
		Root:         http.FS(frontendAssets),
		Browse:       false,
		NotFoundFile: "index.html",
	}))
}
