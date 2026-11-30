package v1_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	apiv1 "github.com/golang-malawi/qatarina/internal/api/v1"
	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/services"
)

type stubProjectService struct {
	services.ProjectService
	project *dbsqlc.Project
	err     error
}

func (s stubProjectService) FindByID(context.Context, int64) (*dbsqlc.Project, error) {
	return s.project, s.err
}

func TestGetOneProject(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		project *dbsqlc.Project
		err     error
		want    int
	}{
		{"existing project returns 200", "/projects/1", &dbsqlc.Project{ID: 1, Title: "Demo"}, nil, http.StatusOK},
		{"missing project returns 404", "/projects/999", nil, sql.ErrNoRows, http.StatusNotFound},
		{"wrapped no rows returns 404", "/projects/999", nil, errors.Join(errors.New("ctx"), sql.ErrNoRows), http.StatusNotFound},
		{"other errors return 500", "/projects/999", nil, errors.New("boom"), http.StatusInternalServerError},
		{"non-numeric id returns 400", "/projects/abc", nil, nil, http.StatusBadRequest},
		{"zero id returns 400", "/projects/0", nil, nil, http.StatusBadRequest},
		{"negative id returns 400", "/projects/-1", nil, nil, http.StatusBadRequest},
		{"id beyond int32 returns 400", "/projects/4294967297", nil, nil, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/projects/:projectID", apiv1.GetOneProject(stubProjectService{project: tt.project, err: tt.err}))
			res, err := app.Test(httptest.NewRequest(http.MethodGet, tt.path, nil), -1)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tt.want {
				t.Errorf("expected %d, got %d", tt.want, res.StatusCode)
			}
		})
	}
}
