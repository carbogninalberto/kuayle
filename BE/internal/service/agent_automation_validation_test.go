package service

import (
	"context"
	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestWorkspaceAutomationRejectsUnsafeOrAmbiguousFilters(t *testing.T) {
	label, status := uuid.New(), uuid.New()
	for _, input := range []AutomationInput{
		{Name: "All", Instructions: "Implement", StatusCategory: domain.StatusCategoryUnstarted},
		{Name: "All", Instructions: "Implement", LabelID: &label, StatusID: &status},
		{Name: "All", Instructions: "Implement", LabelID: &label, StatusCategory: "unknown"},
		{Name: "All", Instructions: "Implement", LabelID: &label, StatusCategory: domain.StatusCategoryCompleted},
		{Name: "All", Instructions: "Implement", TeamID: &label, StatusID: &status, StatusCategory: domain.StatusCategoryUnstarted},
	} {
		_, err := (&AgentAutomationService{}).Create(context.Background(), uuid.New(), uuid.New(), input)
		require.ErrorIs(t, err, ErrInvalidAutomation)
	}
}
