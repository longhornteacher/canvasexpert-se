package workflow

import (
	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"errors"
)

func definite(o domain.ActionOutcome) bool {
	return o.Definite()
}
func gradeComplete(g *domain.GradeOperation) bool {
	return g.Complete()
}
func failedOutcome(err error) domain.ActionOutcome {
	status := "failed"
	var ce *canvas.Error
	if errors.As(err, &ce) && ce.Uncertain {
		status = "uncertain"
	}
	return domain.ActionOutcome{Status: status, Message: err.Error()}
}
