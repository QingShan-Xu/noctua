package server

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/service"
)

func (s *api) studioRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/sources", func(w http.ResponseWriter, r *http.Request) {
		sources, err := s.Store.ListSources()
		list(w, sources, err)
	})
	m.HandleFunc("POST /api/v1/sources", func(w http.ResponseWriter, r *http.Request) {
		cfg := model.SourceConfig{Enabled: true}
		if !decode(w, r, &cfg) {
			return
		}
		if err := s.SaveSource(&cfg); err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, 201, cfg)
	})
	m.HandleFunc("POST /api/v1/sources/import-legado", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, err)
			return
		}
		configs, err := s.ImportLegado(data)
		list(w, configs, err)
	})
	m.HandleFunc("PATCH /api/v1/sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ShowOnHome  *bool    `json:"show_on_home"`
			ChartWeight *float64 `json:"chart_weight"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.ShowOnHome == nil && req.ChartWeight == nil {
			problem(w, 400, "missing show_on_home or chart_weight")
			return
		}
		id := r.PathValue("id")
		var (
			v   model.SourceConfig
			err error
		)
		if req.ShowOnHome != nil {
			v, err = s.SetSourceShowOnHome(id, *req.ShowOnHome)
		}
		if err == nil && req.ChartWeight != nil {
			v, err = s.SetSourceChartWeight(id, *req.ChartWeight)
		}
		respond(w, v, err)
	})
	m.HandleFunc("GET /api/v1/sources/home", func(w http.ResponseWriter, r *http.Request) {
		list(w, s.ListHomeSources(r.Context()), r.Context().Err())
	})
	m.HandleFunc("GET /api/v1/sources/discover", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		v, err := s.DiscoverHomeAggregated(r.Context(), q.Get("category"), max(1, page))
		respond(w, v, err)
	})
	m.HandleFunc("GET /api/v1/sources/chart", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		v, err := s.DiscoverUnifiedChart(r.Context(), q.Get("chart"), q.Get("category"), max(1, page))
		respond(w, v, err)
	})
	m.HandleFunc("GET /api/v1/sources/routes", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.ResolveBookRoutes(r.Context(), q.Get("title"), q.Get("author"), q.Get("isbn"))
		respond(w, v, err)
	})
	m.HandleFunc("GET /api/v1/sources/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		v, err := s.SearchAllSources(r.Context(), q.Get("q"), max(1, page))
		list(w, v, err)
	})
	m.HandleFunc("GET /api/v1/sources/{id}/chart", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		v, err := s.DiscoverSourceChart(r.Context(), r.PathValue("id"), q.Get("chart"), q.Get("category"), max(1, page))
		list(w, v, err)
	})
	m.HandleFunc("GET /api/v1/purify", func(w http.ResponseWriter, r *http.Request) {
		rules, err := s.Store.ListPurifyRules()
		list(w, rules, err)
	})
	m.HandleFunc("POST /api/v1/purify", func(w http.ResponseWriter, r *http.Request) {
		rule := model.PurifyRule{Enabled: true}
		if !decode(w, r, &rule) {
			return
		}
		if err := purify.NewEngine(nil).Preview("", rule).Err; err != nil {
			fail(w, err)
			return
		}
		if err := s.Store.SavePurifyRule(&rule); err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, 201, rule)
	})
	m.HandleFunc("POST /api/v1/purify/preview", s.preview)
	for path, remove := range map[string]func(string) error{"sources": s.DeleteSource, "purify": s.Store.DeletePurifyRule} {
		del := func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			if id == "" {
				id = r.URL.Query().Get("id")
			}
			if id == "" {
				var in struct{ ID string }
				if !decode(w, r, &in) {
					return
				}
				id = in.ID
			}
			if id == "" {
				problem(w, 400, "missing ID")
				return
			}
			deleted(w, remove(id))
		}
		m.HandleFunc("DELETE /api/v1/"+path, del)
		m.HandleFunc("DELETE /api/v1/"+path+"/{id}", del)
	}
	m.HandleFunc("POST /api/v1/ai/{action}", s.aiAction)
}

func (s *api) preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		model.PurifyRule
		Rule     *model.PurifyRule `json:"rule"`
		Text     string            `json:"text"`
		SourceID string            `json:"source_id"`
		BookID   string            `json:"book_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Rule == nil && in.Pattern != "" {
		in.Rule = &in.PurifyRule
	}
	if in.Rule != nil {
		diff := purify.NewEngine(nil).Preview(in.Text, *in.Rule)
		if diff.Err != nil {
			fail(w, diff.Err)
			return
		}
		jsonOut(w, 200, map[string]any{"before": diff.Before, "after": diff.After, "matches": diff.Matches})
		return
	}
	rules, err := s.Store.ListPurifyRules()
	if err != nil {
		fail(w, err)
		return
	}
	result := purify.NewEngine(rules).Apply(in.Text, purify.ApplyOptions{BookID: in.BookID, SourceID: in.SourceID})
	jsonOut(w, 200, map[string]any{"before": in.Text, "after": result.Text, "applied": result.Applied})
}

func (s *api) aiAction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BookID                     string `json:"book_id"`
		Current                    *int   `json:"current_chapter_index"`
		Chapter                    *int   `json:"chapter_index"`
		Offset                     *int   `json:"char_offset"`
		Question, Query, Selection string
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Current == nil {
		in.Current = in.Chapter
	}
	if in.Current == nil || in.BookID == "" || in.Chapter != nil && *in.Chapter != *in.Current {
		problem(w, 400, "specify book and current chapter")
		return
	}
	var end []int
	if in.Offset != nil {
		end = []int{*in.Offset}
	}
	ctx, id, index := r.Context(), in.BookID, *in.Current
	var result any
	var err error
	switch r.PathValue("action") {
	case "ask":
		if in.Question == "" {
			in.Question = in.Query
		}
		if strings.TrimSpace(in.Question) == "" {
			problem(w, 400, "missing question")
			return
		}
		result, err = s.AskBook(ctx, id, index, in.Question, end...)
	case "recap":
		result, err = s.Recap(ctx, id, index, end...)
	case "gloss":
		result, err = s.MarginGloss(ctx, id, index, in.Selection, end...)
	case "characters":
		result, err = s.ExtractCharacters(ctx, id, index, end...)
	default:
		problem(w, 404, "unknown AI action")
		return
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, service.ErrBoundary) {
		problem(w, 502, "model unavailable or returned an invalid answer")
		return
	}
	respond(w, result, err)
}
