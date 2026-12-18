package v1

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v4"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
)

// visibleOnly lets the user see only the given projects.
type visibleOnly struct {
	services.AccessService
	all bool
	ids []int64
}

func (v visibleOnly) VisibleProjects(context.Context, int64) (services.ProjectFilter, error) {
	filter := services.ProjectFilter{All: v.all, IDs: map[int64]struct{}{}}
	for _, id := range v.ids {
		filter.IDs[id] = struct{}{}
	}
	return filter, nil
}

func TestLimitInboxToVisible(t *testing.T) {
	cases := []struct {
		name        string
		access      visibleOnly
		requested   []int32
		wantVisible bool
		want        []int32
	}{
		{"super admin keeps the request", visibleOnly{all: true}, nil, true, nil},
		{"no filter becomes the visible projects", visibleOnly{ids: []int64{3}}, nil, true, []int32{3}},
		{"hidden projects are dropped", visibleOnly{ids: []int64{3}}, []int32{3, 4}, true, []int32{3}},
		{"only hidden projects leaves nothing", visibleOnly{ids: []int64{3}}, []int32{4}, false, []int32{}},
		{"no visible project leaves nothing", visibleOnly{}, nil, false, []int32{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			var gotVisible bool
			var got []int32
			app.Get("/", func(c *fiber.Ctx) error {
				c.Locals("user", &jwt.Token{Claims: jwt.MapClaims{"UserID": float64(1)}})
				params := &schema.InboxFilterParams{Projects: tc.requested}
				visible, err := limitInboxToVisible(c, tc.access, params)
				if err != nil {
					return err
				}
				gotVisible, got = visible, params.Projects
				return nil
			})
			if _, err := app.Test(httptest.NewRequest("GET", "/", nil)); err != nil {
				t.Fatal(err)
			}
			if gotVisible != tc.wantVisible || fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("got visible=%v projects=%v, want %v %v", gotVisible, got, tc.wantVisible, tc.want)
			}
		})
	}
}

func TestParseInboxFiltersNotRunOnly(t *testing.T) {
	app := fiber.New()
	var got bool
	app.Get("/", func(c *fiber.Ctx) error {
		c.Locals("user", &jwt.Token{Claims: jwt.MapClaims{"UserID": float64(1)}})
		got = parseInboxFilters(c).NotRunOnly
		return nil
	})

	if _, err := app.Test(httptest.NewRequest("GET", "/?notRunOnly=true", nil)); err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("notRunOnly query parameter was not parsed")
	}
}
