package httpapi

import (
	"net/http"

	"icedot.local/server/internal/agent"
)

// listTasks returns the bot's active schedules and recent background jobs.
func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	scs, err := s.store.Schedules(r.Context(), b.UserID, b.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	jobs, err := s.store.Jobs(r.Context(), b.UserID, b.ID, 20)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	sv := make([]agent.ScheduleView, len(scs))
	for i, sc := range scs {
		sv[i] = agent.ViewSchedule(sc)
	}
	jv := make([]agent.JobView, len(jobs))
	for i, j := range jobs {
		jv[i] = agent.ViewJob(j)
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedules": sv, "jobs": jv})
}

// cancelTask cancels a schedule (sch_…) or stops a running job (job_…).
func (s *Server) cancelTask(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	if err := s.runner.CancelTask(r.Context(), b.UserID, b.ID, r.PathValue("task")); err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
