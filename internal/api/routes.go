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

	// Project access control (discussion #464). Every route that touches a
	// project's data names the permission it needs: view for reading, edit for
	// creating and changing, admin for deleting, members and settings. The
	// references say where the request names the project or the thing in it;
	// every one named must pass.
	const (
		view  = services.PermissionView
		edit  = services.PermissionEdit
		admin = services.PermissionAdmin
	)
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
		usersV1.Get("/:userID/owned-projects", apiv1.ListUserOwnedProjects(api.AccessService, api.UserService, api.logger))
		usersV1.Delete("/:userID", apiv1.DeleteUser(api.AccessService, api.logger))
	}

	projectsV1 := router.Group("/v1/projects", authenticationMiddleware)
	{
		projectsV1.Get("", apiv1.ListProjects(api.ProjectsService, api.AccessService))
		// Any signed-in user can create a project and becomes its owner and admin
		projectsV1.Post("", apiv1.CreateProject(api.ProjectsService, api.TestPlansService, &api.Config.Platform, api.logger))
		projectsV1.Get("/query", apiv1.SearchProjects(api.ProjectsService, api.AccessService, api.logger))
		projectsV1.Get("/:projectID/test-cases", can(view, project), apiv1.GetProjectTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-plans", can(view, project), apiv1.GetProjectTestPlans(api.TestPlansService, api.logger))
		projectsV1.Get("/:projectID/test-runs", can(view, project), apiv1.GetProjectTestRuns(api.TestRunsService, api.logger))
		projectsV1.Get("/:projectID/testers", can(view, project), apiv1.GetProjectTesters(api.ProjectsService, api.TesterService, api.logger))
		projectsV1.Post("/:projectID/testers/assign", can(edit, project), apiv1.AssignTesters(api.TesterService, api.logger))
		projectsV1.Post("/:projectID/testers/:userID/role", can(edit, project), apiv1.UpdateProjectTesterRole(api.TesterService, api.logger))
		projectsV1.Delete("/:projectID/testers/:userID", can(admin, project), apiv1.RemoveProjectTester(api.TesterService, api.logger))
		projectsV1.Get("/:projectID", can(view, project), apiv1.GetOneProject(api.ProjectsService))
		projectsV1.Post("/:projectID", can(admin, project), apiv1.UpdateProject(api.ProjectsService, api.logger))
		projectsV1.Delete("/:projectID", can(admin, project), apiv1.DeleteProject(api.ProjectsService, api.logger))
		projectsV1.Get("/:projectID/modules", can(view, project), apiv1.GetProjectModules(api.ModuleService, api.logger))
		projectsV1.Get("/:projectID/test-cases/closed", can(view, project), apiv1.ListClosedTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-cases/failing", can(view, project), apiv1.ListFailingTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-cases/scheduled", can(view, project), apiv1.ListScheduledTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/test-cases/blocked", can(view, project), apiv1.ListBlockedTestCases(api.TestCasesService, api.logger))
		projectsV1.Get("/:projectID/environments", can(view, project), apiv1.ListEnvironments(api.EnvironmentService, api.logger))
		projectsV1.Post("/:projectID/environments", can(edit, project), apiv1.CreateEnvironment(api.EnvironmentService, api.logger))
		projectsV1.Post("/:projectID/environments/:environmentID", can(edit, project, inPath(services.ResourceEnvironment, "environmentID")), apiv1.UpdateEnvironment(api.EnvironmentService, api.logger))
		projectsV1.Delete("/:projectID/environments/:environmentID", can(admin, project, inPath(services.ResourceEnvironment, "environmentID")), apiv1.DeleteEnvironment(api.EnvironmentService, api.logger))
		projectsV1.Get("/:projectID/test-cases/suggested", can(view, project), apiv1.ListSuggestedTestCases(api.TestCasesService, api.logger))
		projectsV1.Post("/:projectID/archive", can(admin, project), apiv1.ArchiveProject(api.ProjectsService, api.logger))
		projectsV1.Post("/:projectID/unarchive", can(admin, project), apiv1.UnarchiveProject(api.ProjectsService, api.logger))
		projectsV1.Get("/:projectID/test-case-template", can(view, project), apiv1.GetProjectTestCaseTemplate(api.ProjectsService, api.logger))
		projectsV1.Post("/:projectID/test-case-template", can(admin, project), apiv1.AddProjectTestCaseTemplate(api.ProjectsService, api.logger))
		projectsV1.Post("/:projectID/automated-testing", can(admin, project), apiv1.UpdateAutomatedTesting(api.ProjectsService, api.logger))
		projectsV1.Get("/:projectID/summary", can(view, project), apiv1.GetProjectTestCasesSummary(api.TestCasesService, api.logger))

		// Members, ownership and visibility
		projectsV1.Get("/:projectID/access", can(view, project), apiv1.GetMyProjectAccess())
		projectsV1.Get("/:projectID/members", can(view, project), apiv1.ListProjectMembers(api.AccessService, api.logger))
		projectsV1.Post("/:projectID/members", can(admin, project), apiv1.AddProjectMember(api.AccessService, api.logger))
		projectsV1.Put("/:projectID/members/:userID", can(admin, project), apiv1.UpdateProjectMemberRole(api.AccessService, api.logger))
		// Admins remove members; any member may remove themselves, which the service checks
		projectsV1.Delete("/:projectID/members/:userID", can(view, project), apiv1.RemoveProjectMember(api.AccessService, api.logger))
		// Only the owner or a super admin, which the service checks
		projectsV1.Post("/:projectID/transfer-ownership", can(admin, project), apiv1.TransferProjectOwnership(api.AccessService, api.logger))
		projectsV1.Post("/:projectID/visibility", can(admin, project), apiv1.UpdateProjectVisibility(api.AccessService, api.logger))
		projectsV1.Get("/:projectID/access-audit", can(admin, project), apiv1.ListProjectAccessAudit(api.AccessService, api.logger))
	}

	modulesV1 := router.Group("/v1/modules", authenticationMiddleware)
	{
		modulesV1.Post("", can(edit, projectInBody), apiv1.CreateModule(api.ModuleService, api.logger))
		modulesV1.Get("/:moduleID", can(view, module), apiv1.GetOneModule(api.ModuleService, api.logger))
		modulesV1.Get("", apiv1.GetAllModules(api.ModuleService, api.AccessService, api.logger))
		modulesV1.Post("/:moduleID", can(edit, module, inBody(services.ResourceModule, "parent_module_id").orSkip()), apiv1.UpdateModule(api.ModuleService, api.logger))
		modulesV1.Delete("/:moduleID", can(admin, module), apiv1.DeleteModule(api.ModuleService, api.logger))
		modulesV1.Post("/:moduleID/freeze", can(edit, module), apiv1.FreezeModule(api.ModuleService, api.logger))
		modulesV1.Post("/:moduleID/unfreeze", can(edit, module), apiv1.UnfreezeModule(api.ModuleService, api.logger))

	}

	pagesV1 := router.Group("/v1/pages", authenticationMiddleware)
	{
		pagesV1.Post("", can(edit, inBody(services.ResourceProject, "projectId")), apiv1.CreatePage(api.PageService, api.logger))
		pagesV1.Get("/:pageID", can(view, page), apiv1.GetOnePage(api.PageService, api.logger))
		pagesV1.Get("", apiv1.GetAllPages(api.PageService, api.AccessService, api.logger))
		// The update handler reads the page from the body, so both are checked
		pagesV1.Post("/:pageID", can(edit, page, inBody(services.ResourcePage, "id").orSkip(), inBody(services.ResourceProject, "projectId").orSkip()), apiv1.UpdatePage(api.PageService, api.logger))
		pagesV1.Delete("/:pageID", can(admin, page), apiv1.DeletePage(api.PageService, api.logger))
	}

	meV1 := router.Group("/v1/me", authenticationMiddleware)
	{
		meV1.Get("/test-cases/inbox", apiv1.ListAssignedTestCases(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/unseen-count", apiv1.GetInboxUnseenCount(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/filter-options", apiv1.GetInboxFilterOptions(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/:testCaseID/navigation", apiv1.GetInboxNavigation(api.TestCasesService, api.AccessService, api.logger))
		meV1.Get("/test-cases/inbox/:testCaseID", can(view, testCase), apiv1.GetAssignedTestCase(api.TestCasesService, api.logger))
		meV1.Post("/test-cases/inbox/:testCaseID/view", apiv1.MarkInboxTestCaseViewed(api.TestCasesService, api.logger))
		meV1.Get("/test-cases/summary", apiv1.GetExecutionSummary(api.TestCasesService, api.logger))
	}

	testCasesV1 := router.Group("/v1/test-cases", authenticationMiddleware)
	{
		testCasesV1.Get("", apiv1.ListTestCases(api.TestCasesService, api.AccessService, api.logger))
		testCasesV1.Post("", can(edit, projectInBody), apiv1.CreateTestCase(api.TestCasesService, api.ProjectsService, api.logger, api.Config))
		testCasesV1.Post("/validate-script", apiv1.ValidateTestCaseScript(api.logger, api.Config))
		testCasesV1.Post("/import-file", can(edit, inBody(services.ResourceProject, "projectID")), apiv1.ImportTestCasesFromFile(api.TestCasesService, api.TestCaseImportService, api.logger))
		testCasesV1.Post("/export-file", can(view, inBody(services.ResourceProject, "selection.project_id").orSkip()), apiv1.ExportFileFromTestCases(api.TestCasesService, api.logger))
		testCasesV1.Post("/bulk", can(edit, projectInBody), apiv1.BulkCreateTestCases(api.TestCasesService, api.logger))
		testCasesV1.Post("/bulk-delete", can(admin, inBody(services.ResourceProject, "selection.project_id")), apiv1.BulkDeleteTestCases(api.TestCasesService, api.logger))
		testCasesV1.Post("/bulk-transfer", can(edit, inBody(services.ResourceProject, "selection.project_id"), inBody(services.ResourceProject, "target_project_id")), apiv1.BulkTransferTestCases(api.TestCasesService, api.logger))
		testCasesV1.Post("/selection-drafts", can(view, inBody(services.ResourceProject, "selection.project_id")), apiv1.ListSelectionDrafts(api.TestCasesService, api.logger))
		testCasesV1.Get("/query", apiv1.SearchTestCases(api.TestCasesService, api.AccessService))
		testCasesV1.Post("/github-import", can(edit, projectInBody), apiv1.ImportIssuesFromGitHubAsTestCases(api.ProjectsService, api.TestCasesService, api.logger))
		testCasesV1.Post("/suggest", can(edit, projectInBody), apiv1.SuggestTestCase(api.TestCasesService, api.logger))
		testCasesV1.Get("/:testCaseID", can(view, testCase), apiv1.GetOneTestCase(api.TestCasesService))
		// The update handler reads the test case and project from the body, so they are checked too
		testCasesV1.Post("/:testCaseID", can(edit, testCase, inBody(services.ResourceTestCase, "id").orSkip(), projectInBody.orSkip()), apiv1.UpdateTestCase(api.TestCasesService, api.ProjectsService, api.logger, api.Config))
		testCasesV1.Delete("/:testCaseID", can(admin, testCase), apiv1.DeleteTestCase(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/mark-draft", can(edit, testCase), apiv1.MarkTestCaseAsDraft(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/unmark-draft", can(edit, testCase), apiv1.UnMarkTestCaseAsDraft(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/accept", can(edit, testCase), apiv1.AcceptSuggestedTestCase(api.TestCasesService, api.logger))
		testCasesV1.Delete("/:testCaseID/reject", can(edit, testCase), apiv1.RejectSuggestedTestCase(api.TestCasesService, api.logger))
		testCasesV1.Post("/:test_case_id/execute", can(edit, inPath(services.ResourceTestCase, "test_case_id"), inBody(services.ResourceTestPlan, "test_plan_id").orSkip()), apiv1.ExecuteTestCase(api.TestCasesService, api.TestRunsService, api.logger, api.Config))
		testCasesV1.Post("/:testCaseID/branch", can(edit, testCase), apiv1.BranchTestCase(api.TestCasesService, api.logger))
		testCasesV1.Post("/:testCaseID/transfer", can(edit, testCase, inBody(services.ResourceProject, "target_project_id")), apiv1.TransferTestCase(api.TestCasesService, api.logger))
		testCasesV1.Get("/:testCaseID/relations", can(view, testCase), apiv1.ListTestCaseRelations(api.TestCaseRelationService, api.logger))
		testCasesV1.Post("/:testCaseID/relations", can(edit, testCase), can(view, inBody(services.ResourceTestCase, "related_test_case_id")), apiv1.CreateTestCaseRelation(api.TestCaseRelationService, api.logger))
		testCasesV1.Delete("/:testCaseID/relations/:relationID", can(edit, testCase), apiv1.DeleteTestCaseRelation(api.TestCaseRelationService, api.logger))
	}

	testPlansV1 := router.Group("/v1/test-plans", authenticationMiddleware)
	{
		testPlansV1.Get("", apiv1.ListTestPlans(api.TestPlansService, api.AccessService, api.logger))
		testPlansV1.Post("", can(edit, projectInBody), apiv1.CreateTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Get("/query", can(view, inQuery(services.ResourceProject, "q")), apiv1.SearchTestPlans(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID", can(view, testPlan), apiv1.GetOneTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID", can(edit, testPlan), apiv1.UpdateTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID/test-cases", can(view, testPlan), apiv1.GetTestPlanTestCases(api.TestCasesService, api.logger))
		testPlansV1.Post("/:testPlanID/test-cases", can(edit, testPlan, inBody(services.ResourceTestPlan, "test_plan_id").orSkip(), projectInBody.orSkip()), apiv1.AssignTestsToPlan(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID/script-test-cases", can(view, testPlan), apiv1.GetScriptTestPlanTestCases(api.TestCasesService, api.logger))
		testPlansV1.Get("/:testPlanID/test-runs", can(view, testPlan), apiv1.GetTestPlanTestRuns(api.TestPlansService, api.logger))
		testPlansV1.Get("/:testPlanID/tester-progress", can(view, testPlan), apiv1.GetTestPlanTesterProgress(api.TestPlansService, api.logger))
		testPlansV1.Delete("/:testPlanID", can(admin, testPlan), apiv1.DeleteTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/close", can(edit, testPlan), apiv1.CloseTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/reopen", can(edit, testPlan), apiv1.ReopenTestPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/environment", can(edit, testPlan), apiv1.ChangeEnvironment(api.TestPlansService, api.logger))

		testPlansV1.Post("/:testPlanID/test-cases/batch", can(edit, testPlan, inBody(services.ResourceTestPlan, "test_plan_id").orSkip(), projectInBody.orSkip()), apiv1.BatchAssignTestCasesToPlan(api.TestPlansService, api.logger))
		testPlansV1.Post("/:testPlanID/test-cases/:testCaseID/urgency", can(edit, testPlan), apiv1.UpdateTestPlanCaseUrgency(api.TestPlansService, api.logger))

		commentsV1 := testPlansV1.Group("/:testPlanID/comments")
		{
			commentsV1.Get("", can(view, testPlan), apiv1.ListTestPlanComments(api.TestPlansService, api.logger))
			commentsV1.Post("", can(edit, testPlan, inBody(services.ResourceTestPlan, "test_plan_id").orSkip()), apiv1.CreateTestPlanComment(api.TestPlansService, api.logger))
			commentsV1.Put("/:commentID", can(edit, testPlan), apiv1.UpdateTestPlanComment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Delete("/:commentID", can(edit, testPlan), apiv1.DeleteTestPlanComment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Post("/attachments", can(edit, testPlan), apiv1.UploadTestPlanCommentAttachment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Get("/attachments/:attachmentID", can(view, testPlan), apiv1.GetTestPlanCommentAttachment(api.TestPlansService, api.Config.Storage, api.logger))
			commentsV1.Put("/:commentID/reaction", can(edit, testPlan), apiv1.SetTestPlanCommentReaction(api.TestPlansService, api.logger))
			commentsV1.Delete("/:commentID/reaction", can(edit, testPlan), apiv1.RemoveTestPlanCommentReaction(api.TestPlansService, api.logger))
			commentsV1.Post("/:commentID/convert", can(edit, testPlan), apiv1.ConvertCommentToTestCase(api.TestPlansService, api.logger))
		}
	}

	testRunsV1 := router.Group("/v1/test-runs", authenticationMiddleware)
	{
		testRunsV1.Get("", apiv1.ListTestRuns(api.TestRunsService, api.AccessService, api.logger))
		testRunsV1.Post("", can(edit, projectInBody, inBody(services.ResourceTestPlan, "test_plan_id").orSkip(), inBody(services.ResourceTestCase, "test_case_id").orSkip()), apiv1.CreateTestRun(api.TestRunsService, api.logger))
		testRunsV1.Get("/query", can(view, inQuery(services.ResourceProject, "q")), apiv1.SearchTestRuns(api.TestRunsService, api.logger))
		testRunsV1.Post("/bulk/commit", can(edit, inBodyArray(services.ResourceTestRun, "test_results", "test_run_id")), apiv1.CommitBulkTestRun(api.TestRunsService, api.logger))
		testRunsV1.Get("/:testRunID", can(view, testRun), apiv1.GetOneTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID", can(edit, testRun), apiv1.UpdateTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/commit", can(edit, testRun), apiv1.CommitTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/feedback", can(edit, testRun), apiv1.RecordTestRunFeedback(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/execute", can(edit, testRun), apiv1.ExecuteTestRun(api.TestRunsService, api.TestCasesService, api.logger, api.Config))
		testRunsV1.Get("/:testRunID/stream", can(view, testRun), apiv1.StreamTestRunLogs(api.TestRunsService, api.logger))
		testRunsV1.Delete("/:testRunID", can(admin, testRun), apiv1.DeleteTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:testRunID/close", can(edit, testRun), apiv1.CloseTestRun(api.TestRunsService, api.logger))
		testRunsV1.Post("/:resultID/attachments", can(edit, inPath(services.ResourceTestRunResult, "resultID")), apiv1.UploadAttachment(api.TestRunsService, api.logger))
		testRunsV1.Get("/:resultID/attachments", can(view, inPath(services.ResourceTestRunResult, "resultID")), apiv1.ListAttachments(api.TestRunsService, api.logger))
	}

	testersV1 := router.Group("/v1/testers", authenticationMiddleware)
	{
		testersV1.Get("", apiv1.ListTesters(api.TesterService, api.AccessService, api.logger))
		testersV1.Get("/query", can(view, inQuery(services.ResourceProject, "q")), apiv1.SearchTesters(api.TesterService, api.logger))
		testersV1.Get("/:testerID", apiv1.GetOneTester(api.TesterService, api.AccessService, api.logger))
		testersV1.Post("/invite", can(edit, projectInBody), apiv1.InviteTester(api.TesterService, api.logger))
		// These act on a user's tester records in every project at once, so
		// only super admins may use them; project admins use the routes under
		// /v1/projects/{projectID}/testers.
		testersV1.Post("/:testerID/update-role", api.requireSuperAdmin(), apiv1.UpdateTesterRole(api.TesterService, api.logger))
		testersV1.Delete("/:testerID", api.requireSuperAdmin(), apiv1.DeleteTester(api.TesterService, api.logger))
	}

	orgsV1 := router.Group("/v1/orgs", authenticationMiddleware)
	{
		orgsV1.Get("", apiv1.ListOrgs(api.OrgService, api.logger))
		orgsV1.Post("", apiv1.CreateOrg(api.OrgService, api.logger))
		orgsV1.Get("/:orgID", apiv1.GetOrg(api.OrgService, api.logger))
		orgsV1.Put("/:orgID", apiv1.UpdateOrg(api.OrgService, api.logger))
		orgsV1.Delete("/:orgID", apiv1.DeleteOrg(api.OrgService, api.logger))
	}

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
		reportsV1.Post("", can(edit, project, projectInBody.orSkip(), inBody(services.ResourceTestPlan, "test_plan_id").orSkip()), apiv1.CreateReport(api.ReportService, api.logger))
		reportsV1.Delete("/:reportID", can(admin, project, report), apiv1.DeleteReport(api.ReportService, api.logger))
		reportsV1.Get("/:reportID/download", can(view, project, report), apiv1.DownloadReport(api.ReportService, api.logger))
		reportsV1.Get("/:reportID/view", can(view, project, report), apiv1.ViewReport(api.ReportService, api.logger))
	}

	document := inPath(services.ResourceDocument, "documentID")
	documentsV1 := projectsV1.Group("/:projectID/documents")
	{
		documentsV1.Get("", can(view, project), apiv1.ListProjectDocuments(api.DocumentService, api.logger))
		documentsV1.Post("", can(edit, project), apiv1.CreateProjectDocument(api.DocumentService, api.logger))
		documentsV1.Delete("/:documentID", can(admin, project, document), apiv1.DeleteProjectDocument(api.DocumentService, api.logger))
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
