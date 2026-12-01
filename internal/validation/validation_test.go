package validation

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type testItem struct {
	Title string `json:"title" validate:"required"`
}

type testRequest struct {
	Title    string     `json:"title" validate:"required"`
	BaseURL  string     `json:"base_url,omitempty" validate:"omitempty,url"`
	Priority string     `json:"priority,omitempty" validate:"omitempty,oneof=low medium high urgent"`
	Code     string     `json:"code" validate:"omitempty,min=3,max=10"`
	Count    int        `json:"count" validate:"max=5"`
	Items    []testItem `json:"items" validate:"max=2,dive"`
	NoJSON   string     `validate:"omitempty,uuid"`
}

func TestValidateStructMessages(t *testing.T) {
	valid := testRequest{Title: "ok"}

	tests := []struct {
		name    string
		modify  func(r *testRequest)
		field   string
		message string
	}{
		{"required", func(r *testRequest) { r.Title = "" },
			"title", "title is required"},
		{"url", func(r *testRequest) { r.BaseURL = "not-a-url" },
			"base_url", "base_url must be an absolute URL, e.g. https://staging.example.com"},
		{"oneof", func(r *testRequest) { r.Priority = "critical" },
			"priority", "priority must be one of: low, medium, high, urgent"},
		{"string min", func(r *testRequest) { r.Code = "ab" },
			"code", "code must have at least 3 characters (got 2)"},
		{"number max", func(r *testRequest) { r.Count = 6 },
			"count", "count must be at most 5 (got 6)"},
		{"list max", func(r *testRequest) { r.Items = make([]testItem, 3) },
			"items", "items must have at most 2 items (got 3)"},
		{"nested field", func(r *testRequest) { r.Items = []testItem{{Title: "a"}, {}} },
			"items[1].title", "items[1].title is required"},
		{"no json tag", func(r *testRequest) { r.NoJSON = "x" },
			"NoJSON", "NoJSON must be a valid UUID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := valid
			tt.modify(&req)
			errs := ValidateStruct(req)
			if assert.Len(t, errs, 1) {
				assert.Equal(t, tt.field, errs[0].Field)
				assert.Equal(t, tt.message, errs[0].Message)
				assert.Equal(t, tt.message, errs.Error())
			}
		})
	}

	assert.Nil(t, ValidateStruct(valid))
}

func TestValidateStructKeepsRawDetails(t *testing.T) {
	errs := ValidateStruct(testRequest{Title: "ok", Priority: "critical"})
	if assert.Len(t, errs, 1) {
		assert.Equal(t, "testRequest.Priority", errs[0].FailedField)
		assert.Equal(t, "oneof", errs[0].Tag)
		assert.Equal(t, "low medium high urgent", errs[0].Value)
	}
}

func TestErrorJoinsMessages(t *testing.T) {
	errs := ValidateStruct(testRequest{BaseURL: "nope"})
	assert.Equal(t, "title is required; base_url must be an absolute URL, e.g. https://staging.example.com", errs.Error())
}
