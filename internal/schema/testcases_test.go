package schema

import (
	"testing"

	"github.com/golang-malawi/qatarina/internal/database/dbsqlc"
	"github.com/golang-malawi/qatarina/internal/validation"
	"github.com/stretchr/testify/assert"
)

func TestValidateBulkTestCases(t *testing.T) {
	one := CreateTestCaseRequest{}
	bulkRequest := BulkCreateTestCases{
		ProjectID: 1,
		TestCases: make([]CreateTestCaseRequest, 0),
	}
	for i := 0; i < 101; i++ {
		bulkRequest.TestCases = append(bulkRequest.TestCases, one)
	}
	err := validation.ValidateStruct(bulkRequest)
	assert.NotNil(t, err)
	assert.ErrorContains(t, err, "test_cases must have at most 100 items (got 101)")
}

func TestParsePriorityLevel(t *testing.T) {
	assert.Equal(t, dbsqlc.PriorityLevelLow, ParsePriorityLevel("low"))
	assert.Equal(t, dbsqlc.PriorityLevelHigh, ParsePriorityLevel(" HIGH "))
	assert.Equal(t, dbsqlc.PriorityLevelUrgent, ParsePriorityLevel("urgent"))
	assert.Equal(t, dbsqlc.PriorityLevelMedium, ParsePriorityLevel("medium"))
	assert.Equal(t, dbsqlc.PriorityLevelMedium, ParsePriorityLevel(""))
	assert.Equal(t, dbsqlc.PriorityLevelMedium, ParsePriorityLevel("critical"))
}

func TestValidatePriorityAndUrgency(t *testing.T) {
	err := validation.ValidateStruct(UpdateTestPlanCaseUrgencyRequest{Urgency: "critical"})
	assert.ErrorContains(t, err, "must be one of: low, medium, high, urgent")

	err = validation.ValidateStruct(UpdateTestPlanCaseUrgencyRequest{Urgency: "urgent"})
	assert.Nil(t, err)

	err = validation.ValidateStruct(AssignTestsToPlanRequest{
		ProjectID:    1,
		PlanID:       1,
		PlannedTests: []TestCaseAssignment{{TestCaseID: "x", UserIDs: []int64{1}, Urgency: "critical"}},
	})
	assert.ErrorContains(t, err, "must be one of: low, medium, high, urgent")
}

func TestValidateAssignAllTestCasesToPlan(t *testing.T) {
	// all_test_cases replaces planned_tests
	err := validation.ValidateStruct(AssignTestsToPlanRequest{
		ProjectID:    1,
		PlanID:       1,
		AllTestCases: &ProjectTestCaseSelection{UserIDs: []int64{1}},
	})
	assert.Nil(t, err)

	err = validation.ValidateStruct(AssignTestsToPlanRequest{ProjectID: 1, PlanID: 1})
	assert.ErrorContains(t, err, "is required when all_test_cases is not given")

	err = validation.ValidateStruct(AssignTestsToPlanRequest{
		ProjectID:    1,
		PlanID:       1,
		AllTestCases: &ProjectTestCaseSelection{},
	})
	assert.ErrorContains(t, err, "all_test_cases.user_ids is required")

	err = validation.ValidateStruct(AssignTestsToPlanRequest{
		ProjectID: 1,
		PlanID:    1,
		AllTestCases: &ProjectTestCaseSelection{
			UserIDs:             []int64{1},
			ExcludedTestCaseIDs: []string{"not-a-uuid"},
		},
	})
	assert.ErrorContains(t, err, "must be a valid UUID")
}
