package v1

import (
	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

//	 DashboardSummary godoc
//
//		@ID			DashboardSummary
//		@Summary	Get dashboard summary
//		@Description	Returns key metrics for dashboard
//		@Tags			dashboard
//		@Accept			json
//		@Produce		json
//		@Success		200			{object}	schema.DashboardSummaryResponse
//		@Failure		400			{object}	problemdetail.ProblemDetail
//		@Failure		500			{object}	problemdetail.ProblemDetail
//		@Router			/v1/dashboard/summary [get]
func DashboardSummary(dashboardService services.DashboardService, accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		filter, err := visibleProjects(ctx, accessService)
		if err != nil {
			logger.Error(loggedmodule.ApiDashboard, "failed to load visible projects", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to retrieve the dashboard")
		}
		summary, err := dashboardService.GetDashboardSummary(ctx.Context(), filter)
		if err != nil {
			logger.Error(loggedmodule.ApiDashboard, "failed to retrieve dashboard", "error", err)
			return problemdetail.ServerErrorProblem(ctx, "failed to retrieve the dashboard")
		}

		return ctx.JSON(summary)
	}
}
