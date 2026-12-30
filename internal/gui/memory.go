package gui

import (
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/memory"
	"net/http"
	"strings"
)

// memoryView is the Library's Memory tab: every memory, newest change
// first, the projects they are kept for, and whether the agents ticked
// for instructions are given the digest.
type memoryView struct {
	Memories      []*memory.Memory           `json:"memories"`
	Projects      map[string]*memory.Project `json:"projects"`
	Digest        bool                       `json:"digest"`
	DigestOmitWhy bool                       `json:"digestOmitWhy"`
	Agents        []string                   `json:"agents"` // ticked for instructions
	// Suggestions are memories to make global, and procedures to make
	// skills (memory.Suggest)
	Suggestions []memory.Suggestion `json:"suggestions"`
	// GlobalKinds are the kinds a new memory holds everywhere by default,
	// the others in the project the tab is narrowed to (memory.DefaultScope)
	GlobalKinds []string `json:"globalKinds"`
}

func readMemory() (*memoryView, error) {
	ms, ps, err := memory.All()
	if err != nil {
		return nil, err
	}
	omitWhy, err := memory.DigestOmitWhy()
	if err != nil {
		return nil, err
	}
	on, agents, err := library.MemoryInInstructions()
	if err != nil {
		return nil, err
	}
	if ms == nil {
		ms = []*memory.Memory{}
	}
	if ps == nil {
		ps = map[string]*memory.Project{}
	}
	sg, err := memory.Suggest()
	if err != nil {
		return nil, err
	}
	if sg == nil {
		sg = []memory.Suggestion{}
	}
	return &memoryView{Memories: ms, Projects: ps, Digest: on, DigestOmitWhy: omitWhy, Agents: agents, Suggestions: sg, GlobalKinds: memory.GlobalKinds}, nil
}

// memoryChanged publishes the user's change to the agents' instructions
// at once, then answers with the tab as it is now. The publish follows
// what the store says now: a delete takes its text out of the agents'
// files the same moment, an add or edit refreshes the digest without
// waiting for the day's due read (PublishMemory(false) is the immediate
// one; the empty-settings protection still holds). Nothing that failed
// may be dropped — the change's own error, its per-agent problems, the
// publish's error and its problems are all said beside the view, so an
// error and problems together read as both.
func memoryChanged(rw http.ResponseWriter, res *library.Result, err error) {
	published, perr := library.PublishMemory(false)
	v, rerr := readMemory()
	if rerr != nil {
		fail(rw, rerr)
		return
	}
	var probs []string
	if err != nil {
		probs = append(probs, err.Error())
	}
	if res != nil {
		for _, p := range res.Problems {
			probs = append(probs, p.What+": "+p.Error)
		}
	}
	if perr != nil {
		probs = append(probs, perr.Error())
	}
	if published != nil {
		for _, p := range published.Problems {
			probs = append(probs, p.What+": "+p.Error)
		}
	}
	if len(probs) > 0 {
		writeJSON(rw, struct {
			*memoryView
			Problem string `json:"problem"`
		}{v, strings.Join(probs, "; ")})
		return
	}
	writeJSON(rw, v)
}

func memoryRoutes(mux *http.ServeMux) {
	// the tab's numbers and trend: the last days' counts (memory.Stats),
	// 7 unless days says 30
	mux.HandleFunc("GET /api/memory/stats", func(rw http.ResponseWriter, r *http.Request) {
		n := 7
		switch d := r.URL.Query().Get("days"); d {
		case "", "7":
		case "30":
			n = 30
		default:
			http.Error(rw, "days is 7 or 30", http.StatusBadRequest)
			return
		}
		st, err := memory.Stats(n)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, st)
	})
	mux.HandleFunc("GET /api/memory", func(rw http.ResponseWriter, r *http.Request) {
		v, err := readMemory()
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, v)
	})
	// a memory added, or one changed by its id: the user's own from then on
	mux.HandleFunc("POST /api/memory", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
			memory.Input
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		var err error
		if in.ID != "" {
			_, err = memory.Edit(in.ID, in.Input, true)
		} else {
			_, _, err = memory.Save(in.Input, memory.FromUser, nil, nil)
		}
		if err != nil {
			fail(rw, err)
			return
		}
		memoryChanged(rw, nil, nil)
	})
	mux.HandleFunc("POST /api/memory/remove", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if len(in.IDs) == 0 {
			fail(rw, errors.New("name the memories to remove"))
			return
		}
		if err := memory.Remove(in.IDs...); err != nil {
			fail(rw, err)
			return
		}
		memoryChanged(rw, nil, nil)
	})
	// some memories given one status at once: kept, archived or brought
	// back from the Memory tab's Select (RealZeroP27 on X)
	mux.HandleFunc("POST /api/memory/status", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs    []string `json:"ids"`
			Status string   `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if len(in.IDs) == 0 {
			fail(rw, errors.New("name the memories to change"))
			return
		}
		if _, err := memory.SetStatus(in.Status, in.IDs...); err != nil {
			fail(rw, err)
			return
		}
		memoryChanged(rw, nil, nil)
	})
	// a suggestion taken: memories learned in several projects made one
	// that holds everywhere, or a procedure made a skill of the library's
	mux.HandleFunc("POST /api/memory/promote", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if _, err := memory.Promote(in.IDs); err != nil {
			fail(rw, err)
			return
		}
		memoryChanged(rw, nil, nil)
	})
	mux.HandleFunc("POST /api/memory/skill", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if _, _, err := library.MemorySkill(in.ID); err != nil {
			fail(rw, err)
			return
		}
		memoryChanged(rw, nil, nil)
	})
	mux.HandleFunc("POST /api/memory/decline", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Key string `json:"key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := memory.Decline(in.Key); err != nil {
			fail(rw, err)
			return
		}
		memoryChanged(rw, nil, nil)
	})
	mux.HandleFunc("POST /api/memory/digest", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			On      *bool    `json:"on"`
			OmitWhy *bool    `json:"omitWhy"`
			Agents  []string `json:"agents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.On == nil && in.OmitWhy == nil && in.Agents == nil {
			fail(rw, errors.New("specify on, omitWhy or agents"))
			return
		}
		// which agents the digest is written to (the memory settings page's
		// agent chips): set, and the agents' files written, before the rest.
		// A composite request merges every step's result and every step's
		// error, so an earlier step's failure is neither covered by a later
		// step's success nor dropped by an early return: a step that fails
		// hard is recorded and the rest still run, and memoryChanged says
		// errors and problems together at the end
		var res *library.Result
		var errs []error
		if in.Agents != nil {
			r, err := library.SetMemoryDigestAgents(in.Agents)
			if r != nil {
				res = r
			}
			if err != nil {
				errs = append(errs, err)
			}
		}
		// whether the summary gives each memory's why (#7780): set, and
		// the agents' instructions written again, before the switch
		if in.OmitWhy != nil {
			r, err := library.SetMemoryDigestOmitWhy(*in.OmitWhy)
			if r != nil {
				if res == nil {
					res = r
				} else {
					res.Problems = append(res.Problems, r.Problems...)
				}
			}
			if err != nil {
				errs = append(errs, err)
			}
		}
		if in.On != nil {
			r, err := library.SetMemoryInInstructions(*in.On)
			if r != nil {
				if res == nil {
					res = r
				} else {
					res.Problems = append(res.Problems, r.Problems...)
				}
			}
			if err != nil {
				errs = append(errs, err)
			}
		}
		var serr error
		if len(errs) > 0 {
			msgs := make([]string, 0, len(errs))
			for _, e := range errs {
				msgs = append(msgs, e.Error())
			}
			serr = errors.New(strings.Join(msgs, "; "))
		}
		memoryChanged(rw, res, serr)
	})
}
