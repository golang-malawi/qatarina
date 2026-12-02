package mcpserver

import (
	"context"

	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/mark3labs/mcp-go/mcp"
)

func (s *Server) listProjectTesters(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	projectID, err := req.RequireInt("project_id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if errResult := s.authorizeProject(ctx, int64(projectID), services.PermProjectView); errResult != nil {
		return errResult, nil
	}

	testers, err := s.testerService.FindByProjectID(ctx, int64(projectID))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonResult(schema.TesterListResponse{Testers: testers})
}
