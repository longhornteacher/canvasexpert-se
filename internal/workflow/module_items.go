package workflow

import (
	"context"
	"fmt"

	"canvasexpertse/internal/domain"
)

// listModuleItems reads one module's items (first 100, Canvas's page ceiling here).
func (s *Service) listModuleItems(ctx context.Context, courseID, moduleID int64) ([]canvasModuleItem, error) {
	var items []canvasModuleItem
	err := s.Client.List(ctx, fmt.Sprintf("/api/v1/courses/%d/modules/%d/items?per_page=100", courseID, moduleID), &items)
	return items, err
}

// createModuleItem adds one item and classifies Canvas's answer: failed or
// uncertain on a write error, uncertain when no item ID comes back, succeeded
// otherwise. The returned item is whatever Canvas sent, even alongside an error.
// Callers keep their own resume bookkeeping and any content check.
func (s *Service) createModuleItem(ctx context.Context, courseID, moduleID int64, fields map[string]any) (canvasModuleItem, domain.ActionOutcome) {
	var item canvasModuleItem
	err := s.Client.Write(ctx, "POST", fmt.Sprintf("/api/v1/courses/%d/modules/%d/items", courseID, moduleID), map[string]any{"module_item": fields}, &item)
	switch {
	case err != nil:
		return item, failedOutcome(err)
	case item.ID <= 0:
		return item, domain.ActionOutcome{Status: "uncertain", Message: "module response lacks item ID"}
	}
	return item, domain.ActionOutcome{Status: "succeeded", ID: item.ID}
}
