package httpapi

import (
	"errors"
	"net/http"

	"github.com/nightlume/icedot/server/internal/agent"
	"github.com/nightlume/icedot/server/internal/store"
)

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
	sv := make([]agent.ScheduleView, len(scs))
	for i, sc := range scs {
		sv[i] = agent.ViewSchedule(sc, b.Name)
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedules": sv})
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	var in agent.ScheduleInput
	if !decode(w, r, &in) {
		return
	}
	sc, err := s.runner.CreateSchedule(r.Context(), b.UserID, b.ID, in)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, agent.ViewSchedule(sc, b.Name))
}

func (s *Server) cancelTask(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	err := s.store.CancelSchedule(r.Context(), b.UserID, b.ID, r.PathValue("task"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "定时任务不存在或已结束")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listAllSchedules(w http.ResponseWriter, r *http.Request) {
	uid := currentUser(r).ID
	scs, err := s.store.UserSchedules(r.Context(), uid)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	bots, _ := s.store.Bots(r.Context(), uid)
	names := map[string]string{}
	for _, b := range bots {
		names[b.ID] = b.Name
	}
	sv := make([]agent.ScheduleView, len(scs))
	for i, sc := range scs {
		sv[i] = agent.ViewSchedule(sc, names[sc.BotID])
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedules": sv})
}

func (s *Server) cancelScheduleByID(w http.ResponseWriter, r *http.Request) {
	err := s.store.CancelScheduleByID(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "定时任务不存在或已结束")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
