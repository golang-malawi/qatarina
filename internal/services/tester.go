package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/schema"
)

type TesterService interface {
	Assign(ctx context.Context, projectID, userID int64, role string) error
	AssignBulk(ctx context.Context, projectID int64, request *schema.BulkAssignTesters) error
	// FindAll lists testers in the given projects, each user once
	FindAll(ctx context.Context, projects ProjectFilter) ([]schema.Tester, error)
	FindByProjectID(context.Context, int64) ([]schema.Tester, error)
	Invite(context.Context, any) (any, error)
	FindByID(context.Context, int32) (*schema.Tester, error)
	DeleteTester(ctx context.Context, testerID int32) error
	UpdateRole(ctx context.Context, userID int32, role string) error
	UpdateRoleInProject(ctx context.Context, projectID, userID int64, role string) error
	RemoveFromProject(ctx context.Context, projectID, userID int64) error
}

type testerServiceImpl struct {
	queries *dbsqlc.Queries
	logger  logging.Logger
}

func NewTesterService(db *dbsqlc.Queries, logger logging.Logger) TesterService {
	return &testerServiceImpl{
		queries: db,
		logger:  logger,
	}
}

func (s *testerServiceImpl) FindAll(ctx context.Context, projects ProjectFilter) ([]schema.Tester, error) {
	projectTesters, err := s.queries.GetAllProjectTesters(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch project testers: %w", err)
	}

	seen := make(map[int64]bool)
	testers := make([]schema.Tester, 0, len(projectTesters))

	for _, tester := range projectTesters {
		if !projects.Allows(int64(tester.ProjectID)) || seen[int64(tester.UserID)] {
			continue
		}
		seen[int64(tester.UserID)] = true

		testers = append(testers, schema.Tester{
			UserID:      int64(tester.UserID),
			ProjectID:   int64(tester.ProjectID),
			Name:        tester.TesterName.String,
			Email:       tester.TesterEmail,
			Project:     tester.Project,
			Role:        tester.Role,
			LastLoginAt: tester.TesterLastLoginAt.Time.Format(time.DateTime),
			CreatedAt:   tester.CreatedAt.Time.Format(time.DateTime),
			UpdatedAt:   tester.UpdatedAt.Time.Format(time.DateTime),
		})
	}
	return testers, nil
}

func (s *testerServiceImpl) Invite(context.Context, any) (any, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *testerServiceImpl) Assign(ctx context.Context, projectID, userID int64, role string) error {
	// A tester describes someone's job on the project; only people with access
	// to it (organization members and collaborators) can have one
	hasAccess, err := s.queries.HasProjectAccessGrant(ctx, dbsqlc.HasProjectAccessGrantParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	})
	if err != nil {
		return err
	}
	if !hasAccess {
		return ruleError("user %d must be a member of the project's organization or a collaborator before they can be added as a tester", userID)
	}
	_, err = s.queries.AssignTesterToProject(ctx, dbsqlc.AssignTesterToProjectParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
		Role:      role,
		IsActive:  true,
	})
	if err != nil {
		s.logger.Error("tester-service", "failed to assign tester to project", "error", err, "project_id", projectID, "user_id", userID)
		return err
	}
	return nil
}

func (s *testerServiceImpl) AssignBulk(ctx context.Context, projectID int64, request *schema.BulkAssignTesters) error {
	if projectID != request.ProjectID {
		return fmt.Errorf("projectIDs in arguments do not match")
	}
	for _, assignment := range request.Testers {
		err := s.Assign(ctx, projectID, assignment.UserID, assignment.Role)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *testerServiceImpl) FindByProjectID(ctx context.Context, projectID int64) ([]schema.Tester, error) {
	projectTesters, err := s.queries.GetTestersByProject(ctx, int32(projectID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return []schema.Tester{}, nil
		}
		return nil, fmt.Errorf("failed to get tester IDs for project %d: %w", projectID, err)
	}

	seen := make(map[int64]bool)

	testers := make([]schema.Tester, 0, len(projectTesters))
	for _, tester := range projectTesters {
		if seen[int64(tester.UserID)] {
			continue
		}
		seen[int64(tester.UserID)] = true

		testers = append(testers, schema.Tester{
			UserID:      int64(tester.UserID),
			ProjectID:   int64(tester.ProjectID),
			Name:        tester.TesterName.String,
			Email:       tester.TesterEmail,
			Project:     tester.Project,
			Role:        tester.Role,
			LastLoginAt: tester.TesterLastLoginAt.Time.Format(time.DateTime),
			CreatedAt:   tester.CreatedAt.Time.Format(time.DateTime),
			UpdatedAt:   tester.UpdatedAt.Time.Format(time.DateTime),
		})
	}
	return testers, nil
}

func (t *testerServiceImpl) FindByID(ctx context.Context, id int32) (*schema.Tester, error) {
	dbTester, err := t.queries.GetTesterByID(ctx, id)
	if err != nil {
		t.logger.Error("failed to find the project tester", "error", err)
		return nil, err
	}

	tester := &schema.Tester{
		UserID:      int64(dbTester.UserID),
		ProjectID:   int64(dbTester.ProjectID),
		Name:        dbTester.TesterName.String,
		Email:       dbTester.TesterEmail,
		Project:     dbTester.Project,
		Role:        dbTester.Role,
		LastLoginAt: dbTester.TesterLastLoginAt.Time.String(),
		CreatedAt:   dbTester.CreatedAt.Time.String(),
		UpdatedAt:   dbTester.UpdatedAt.Time.String(),
	}
	return tester, nil
}

func (t *testerServiceImpl) DeleteTester(ctx context.Context, testerID int32) error {
	rowsAffected, err := t.queries.DeleteProjectTester(ctx, testerID)
	if err != nil {
		t.logger.Error("tester-service", "failed to delete tester", "error", err)
		return err
	}
	if rowsAffected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (t *testerServiceImpl) UpdateRole(ctx context.Context, userID int32, role string) error {
	rowsAffected, err := t.queries.UpdateProjectTesterRole(ctx, dbsqlc.UpdateProjectTesterRoleParams{
		UserID: userID,
		Role:   role,
	})
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (t *testerServiceImpl) UpdateRoleInProject(ctx context.Context, projectID, userID int64, role string) error {
	rows, err := t.queries.UpdateTesterRoleInProject(ctx, dbsqlc.UpdateTesterRoleInProjectParams{
		Role:      role,
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	})
	if err != nil {
		t.logger.Error("tester-service", "failed to update tester role", "projectID", projectID, "userID", userID, "error", err)
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (t *testerServiceImpl) RemoveFromProject(ctx context.Context, projectID, userID int64) error {
	rows, err := t.queries.DeleteTesterFromProject(ctx, dbsqlc.DeleteTesterFromProjectParams{
		ProjectID: int32(projectID),
		UserID:    int32(userID),
	})
	if err != nil {
		t.logger.Error("tester-service", "failed to remove tester", "projectID", projectID, "userID", userID, "error", err)
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
