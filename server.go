package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/crop-insurance-premium-claim-assistant/internal/crop"
)

const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address; nothing leaves the machine.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time // the clock, swapped in tests
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/premium", s.handlePremium)
	s.mux.HandleFunc("PUT /api/deadline", s.handlePutDeadline)
	s.mux.HandleFunc("DELETE /api/deadline", s.handleDeleteDeadline)
	s.mux.HandleFunc("POST /api/loss", s.handleAddLoss)
	s.mux.HandleFunc("POST /api/loss/report", s.handleAddReport)
	s.mux.HandleFunc("PUT /api/loss/papers", s.handlePapers)
	s.mux.HandleFunc("GET /api/loss/pack.txt", s.handlePack)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

type lossOut struct {
	crop.LossView
	Papers   []crop.DocItem `json:"papers"`
	Gathered []string       `json:"gathered"`
	Pack     string         `json:"pack"`
	Short    string         `json:"short"`
}

type stateResponse struct {
	Now      time.Time         `json:"now"`
	Today    map[string]string `json:"today"`
	DataFile string            `json:"dataFile"`
	Params   []crop.Param      `json:"params"`
	Settings map[string]string `json:"settings"`
	Board    []crop.BoardRow   `json:"board"`
	Counts   map[string]int    `json:"counts"`
	Losses   []lossOut         `json:"losses"`
	Causes   []crop.Cause      `json:"causes"`
	Channels []string          `json:"channels"`
	Notice   string            `json:"packNotice"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	out := stateResponse{Now: now.UTC(), DataFile: s.store.Path(), Causes: crop.Causes(), Channels: crop.Channels, Notice: crop.PackNotice,
		Today: map[string]string{
			"IN": crop.DayIn(crop.India, now).Format("2006-01-02"), "PH": crop.DayIn(crop.Philippines, now).Format("2006-01-02"),
			"INnow": now.In(crop.Zone(crop.India)).Format("2006-01-02T15:04"), "PHnow": now.In(crop.Zone(crop.Philippines)).Format("2006-01-02T15:04"),
		}}
	var perr error
	s.store.Read(func(reg *crop.Register) {
		ps, err := reg.Params()
		if err != nil {
			perr = err
			return
		}
		out.Params = ps.List()
		out.Settings = reg.Settings
		out.Board = crop.Board(reg.Deadlines, now)
		out.Counts = crop.Counts(out.Board)
		out.Losses = []lossOut{}
		for _, v := range reg.Views(now) {
			g := reg.Ticks[crop.Root(reg.Losses, v.ID).ID]
			if g == nil {
				g = []string{}
			}
			out.Losses = append(out.Losses, lossOut{LossView: v, Papers: crop.Documents(v.Loss), Gathered: g, Pack: crop.PackText(v), Short: crop.ShortMessage(v)})
		}
	})
	if perr != nil {
		writeError(w, http.StatusInternalServerError, perr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePremium(w http.ResponseWriter, r *http.Request) {
	var in crop.PremiumInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var ps crop.Params
	var err error
	s.store.Read(func(reg *crop.Register) { ps, err = reg.Params() })
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	res, err := crop.Premium(in, ps)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePutDeadline(w http.ResponseWriter, r *http.Request) {
	var d crop.Deadline
	if err := decodeBody(r, &d); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved crop.Deadline
	if err := s.store.Write(func(reg *crop.Register) (err error) { saved, err = reg.PutDeadline(d); return }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteDeadline(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(reg *crop.Register) error { return reg.DeleteDeadline(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

func (s *Server) handleAddLoss(w http.ResponseWriter, r *http.Request) {
	var in crop.LossInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved crop.Loss
	if err := s.store.Write(func(reg *crop.Register) (err error) { saved, err = reg.AddLoss(in, s.now()); return }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAddReport(w http.ResponseWriter, r *http.Request) {
	var ev crop.Event
	if err := decodeBody(r, &ev); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved crop.Event
	if err := s.store.Write(func(reg *crop.Register) (err error) { saved, err = reg.AddEvent(ev, s.now()); return }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePapers(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LossID   string   `json:"lossId"`
		Gathered []string `json:"gathered"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *crop.Register) error { return reg.SetTicks(in.LossID, in.Gathered) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (s *Server) handlePack(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var text string
	s.store.Read(func(reg *crop.Register) {
		for _, l := range reg.Losses {
			if l.ID == id {
				text = crop.PackText(crop.View(l, reg.Losses, reg.Events, s.now()))
			}
		}
	})
	if text == "" {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no loss %q", id))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// the file name carries the random record id only, never a farmer's name or policy number
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"crop-loss-report-%s.txt\"", id))
	_, _ = io.WriteString(w, text)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Settings map[string]string `json:"settings"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Settings == nil {
		in.Settings = map[string]string{}
	}
	if _, err := crop.ResolveParams(in.Settings); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *crop.Register) error { reg.Settings = in.Settings; return nil }); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func decodeBody(r *http.Request, target any) error {
	// A page on another site can send a plain-text POST to this address without
	// asking, and a loss so planted could never be deleted; it cannot send JSON
	// without a preflight this server never answers.
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("send the request as application/json")
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
