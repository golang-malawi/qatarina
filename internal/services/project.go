package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/schema"
)

type ProjectService interface {
	Create(context.Context, *schema.NewProjectRequest) (*dbsqlc.Project, error)
	FindAll(context.Context) ([]dbsqlc.Project, error)
	FindByID(context.Context, int64) (*dbsqlc.Project, error)
	Update(context.Context, schema.UpdateProjectRequest) (bool, error)
	DeleteProject(context.Context, int64) error
	Search(context.Context, string) ([]dbsqlc.Project, error)
	ArchiveProject(context.Context, int64) error
	UnarchiveProject(context.Context, int64) error
	AddProjectTestCaseTemplate(ctx context.Context, projectID int64, template string) error
	GetProjectTestCaseTemplate(context.Context, int64) (*string, error)
	UpdateAutomatedTesting(ctx context.Context, req *schema.UpdateAutomatedTestingRequest) error
}

type projectServiceImpl struct {
	name          loggedmodule.Name
	db            *dbsqlc.Queries
	logger        logging.Logger
	moduleService ModuleService
	rawDB         *sql.DB
	accessService AccessService
}

func NewProjectService(rawDB *sql.DB, db *dbsqlc.Queries, logger logging.Logger, moduleService ModuleService, accessService AccessService) ProjectService {
	return &projectServiceImpl{
		name:          "projects-service",
		db:            db,
		logger:        logger,
		moduleService: moduleService,
		rawDB:         rawDB,
		accessService: accessService,
	}
}

// Create implements ProjectService.
func (s *projectServiceImpl) Create(ctx context.Context, request *schema.NewProjectRequest) (*dbsqlc.Project, error) {
	// New projects are public unless the creator asks for a private one
	isPublic := true
	if request.IsPublic != nil {
		isPublic = *request.IsPublic
	}

	// The project and its creator's admin membership are created together, so
	// a project never exists without an admin
	tx, err := s.rawDB.BeginTx(ctx, nil)
	if err != nil {
		s.logger.Error(s.name, "failed to start transaction", "error", err)
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck
	txQueries := s.db.WithTx(tx)

	projectID, err := txQueries.CreateProject(ctx, dbsqlc.CreateProjectParams{
		Title:                   request.Name,
		Code:                    request.Code,
		Description:             request.Description,
		Version:                 common.NullString(request.Version),
		IsActive:                common.TrueNullBool(),
		IsPublic:                common.NewNullBool(isPublic),
		WebsiteUrl:              common.NullString(request.WebsiteURL),
		GithubUrl:               common.NullString(request.GitHubURL),
		OwnerUserID:             int32(request.ProjectOwnerID),
		CreatedAt:               time.Now(),
		UpdatedAt:               time.Now(),
		AutomatedTestingEnabled: request.AutomatedTestingEnabled,
		SupportedRunners:        request.SupportedRunners,
	})
	if err != nil {
		s.logger.Error(s.name, "failed to create project", "error", err)
		return nil, err
	}
	if err := s.accessService.AddCreatorAsAdmin(ctx, txQueries, int64(projectID), request.ProjectOwnerID); err != nil {
		s.logger.Error(s.name, "failed to add project creator as admin", "projectID", projectID, "error", err)
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error(s.name, "failed to commit new project", "error", err)
		return nil, err
	}

	// Create a default module for the new project
	defaultModule := &schema.CreateProjectModuleRequest{
		ProjectID:   projectID,
		Name:        "Default Module",
		Code:        "DEF",
		Priority:    1,
		Type:        "general",
		Description: "Automatically created default module",
	}

	_, err = s.moduleService.Create(defaultModule)
	if err != nil {
		s.logger.Error(s.name, "failed to create default module", "projectID", projectID, "error", err)
		return nil, err
	}

	// Add the project owner as the default tester for the new project
	_, err = s.db.AssignTesterToProject(ctx, dbsqlc.AssignTesterToProjectParams{
		ProjectID: projectID,
		UserID:    int32(request.ProjectOwnerID),
		Role:      "lead",
		IsActive:  true,
	})
	if err != nil {
		s.logger.Error(s.name, "failed to assign project owner as tester", "projectID", projectID, "userID", request.ProjectOwnerID, "error", err)
		return nil, err
	}

	for _, envReq := range request.Environments {
		sanitized := sanitizeEnvName(envReq.Name)
		if sanitized == "" {
			continue
		}

		_, err := s.db.CreateEnvironment(ctx, dbsqlc.CreateEnvironmentParams{
			ProjectID:   common.NewNullInt32(int32(projectID)),
			Name:        sanitized,
			Description: common.NullString(envReq.Description),
			BaseUrl:     common.NullString(envReq.BaseURL),
		})
		if err != nil {
			s.logger.Error(s.name, "failed to create environment", "error", err)
			return nil, err
		}
	}
	project, err := s.db.GetProject(context.Background(), projectID)
	return &project, err
}

// FindAll implements ProjectService.
func (s *projectServiceImpl) FindAll(ctx context.Context) ([]dbsqlc.Project, error) {
	if projects, err := s.db.ListProjects(context.Background()); err != nil {
		s.logger.Error(s.name, "failed to fetch projects", "error", err)
		return nil, err
	} else {
		return projects, nil
	}
}

// FindByID implements ProjectService.
func (s *projectServiceImpl) FindByID(ctx context.Context, projectID int64) (*dbsqlc.Project, error) {
	if project, err := s.db.GetProject(ctx, int32(projectID)); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error(s.name, "failed to fetch project", "projectID", projectID, "error", err)
		}
		return nil, err
	} else {
		return &project, nil
	}
}

// Update implements ProjectService.
func (s *projectServiceImpl) Update(ctx context.Context, request schema.UpdateProjectRequest) (bool, error) {
	existing, err := s.db.GetProject(ctx, int32(request.ID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	// Ownership only changes through a transfer, which is checked and
	// audited, so an update keeps the current owner
	_, err = s.db.UpdateProject(ctx, dbsqlc.UpdateProjectParams{
		ID:                      int32(request.ID),
		Title:                   request.Name,
		Code:                    request.Code,
		Description:             request.Description,
		WebsiteUrl:              common.NullString(request.WebsiteURL),
		Version:                 common.NullString(request.Version),
		GithubUrl:               common.NullString(request.GitHubURL),
		OwnerUserID:             existing.OwnerUserID,
		ParentProjectID:         common.NewNullInt32(int32(request.ParentProjectID)),
		AutomatedTestingEnabled: request.AutomatedTestingEnabled,
		SupportedRunners:        request.SupportedRunners,
	})

	if err != nil {
		s.logger.Error("failed to update project", "error", err)
		return false, fmt.Errorf("failed to update project %v", err)
	}

	return true, nil
}

// DeleteProject implements ProjectService.
func (s *projectServiceImpl) DeleteProject(ctx context.Context, projectID int64) error {
	if _, err := s.db.DeleteProject(context.Background(), int32(projectID)); err != nil {
		s.logger.Error(s.name, "failed to delete projects", "projectID", projectID, "error", err)
		return err
	}
	return nil
}

func (p *projectServiceImpl) Search(ctx context.Context, keyword string) ([]dbsqlc.Project, error) {
	projects, err := p.db.SearchProject(ctx, common.NullString(keyword))
	if err != nil {
		p.logger.Error("failed to search projects with keyword %q", keyword, err)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}

	}

	return projects, nil
}

func (s *projectServiceImpl) ArchiveProject(ctx context.Context, projectID int64) error {
	_, err := s.db.ArchiveProject(ctx, int32(projectID))
	if err != nil {
		s.logger.Error(s.name, "failed to archive project", "projectID", projectID, "error", err)
		return err
	}
	return nil
}

func (s *projectServiceImpl) UnarchiveProject(ctx context.Context, projectID int64) error {
	_, err := s.db.UnarchiveProject(ctx, int32(projectID))
	if err != nil {
		s.logger.Error(s.name, "failed to unarchive project", "projectID", projectID, "error", err)
		return err
	}
	return nil
}

func sanitizeEnvName(name string) string {
	n := strings.TrimSpace(name)
	n = strings.ToLower(n)
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, n)
	return n
}

func (s *projectServiceImpl) AddProjectTestCaseTemplate(ctx context.Context, projectID int64, template string) error {
	err := s.db.AddProjectTestCaseTemplate(ctx, dbsqlc.AddProjectTestCaseTemplateParams{
		ID:               int32(projectID),
		TestcaseTemplate: common.NullString(template),
	})
	if err != nil {
		s.logger.Error(s.name, "failed to add project test case template", "projectID", projectID, "error", err)
		return err
	}
	return nil
}

func (s *projectServiceImpl) GetProjectTestCaseTemplate(ctx context.Context, projectID int64) (*string, error) {
	tpl, err := s.db.GetProjectTestCaseTemplate(ctx, int32(projectID))
	if err != nil {
		s.logger.Error(s.name, "failed to get project test case template", "projectID", projectID, "error", err)
		return nil, err
	}

	if tpl.Valid {
		return &tpl.String, nil
	}
	return nil, nil
}

func (s *projectServiceImpl) UpdateAutomatedTesting(ctx context.Context, req *schema.UpdateAutomatedTestingRequest) error {
	err := s.db.UpdateAutomatedTesting(ctx, dbsqlc.UpdateAutomatedTestingParams{
		ID:                      int32(req.ProjectID),
		AutomatedTestingEnabled: req.AutomatedTestingEnabled,
		SupportedRunners:        req.SupportedRunners,
	})
	if err != nil {
		s.logger.Error(s.name, "failed to update automated testing setting", "projectID", req.ProjectID, "error", err)
		return err
	}
	return nil
}
