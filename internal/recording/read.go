package recording

import (
	"errors"
	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

// ReadSavedPlan binds the saved plan and revalidates its unchanged intent.
// A target-check receipt is not an offline plan and cannot be loaded here.
func ReadSavedPlan(path string) (Plan, Source, error) {
	raw, binding, err := readSource(path)
	if err != nil {
		return Plan{}, Source{}, err
	}
	var plan Plan
	if planner.DecodeStrictJSON(raw, &plan) != nil || revalidate(plan) != nil {
		return Plan{}, Source{}, errors.New("saved recording plan or source is invalid or changed; regenerate the offline plan")
	}
	return plan, binding, nil
}
