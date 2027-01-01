package browser

import (
	"encoding/json"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// scores remembers how each model did on each kind of task: counts, cost and time,
// never what the tasks were about. Encrypted like everything else that is kept.
type scores struct {
	results agent.Results
	recent  map[int]*agent.Outcome // may still be rated
	tipped  map[agent.Tip]bool     // suggested this session
}

const resultsName = "results"

func (a *App) openResults() {
	a.results, a.recent, a.tipped = agent.Results{}, map[int]*agent.Outcome{}, map[agent.Tip]bool{}
	if raw, err := a.Secrets.Get(resultsName); err == nil && raw != "" {
		json.Unmarshal([]byte(raw), &a.results)
	}
	if a.results == nil {
		a.results = agent.Results{}
	}
}

func (a *App) tips() (out []agent.Tip) { // call with mu held
	s := a.Store.Get()
	for _, sl := range settings.Slots {
		if t, ok := a.results.Tip(sl.ID, s.Slots[sl.ID], s.Slots["reason"]); ok {
			out = append(out, t)
		}
	}
	return
}

func (a *App) saveResults() { // call with mu held
	tips := a.tips()
	a.toUI("results", map[string]any{"results": a.results, "tips": tips})
	a.persist(resultsName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.results) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.results)
		return string(b)
	})
	for _, t := range tips {
		if k := (agent.Tip{Slot: t.Slot, Model: t.Model}); !a.tipped[k] {
			a.tipped[k] = true
			a.toUI("tip", t)
		}
	}
}

func (a *App) taskDone(o agent.Outcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.results.Add(o)
	a.recent[o.ID] = &o
	// Asked about the first two tasks of a model, then about every eighth.
	kind := "quiet"
	if n := a.results[o.Slot][o.Model].Tasks; n <= 2 || n%8 == 0 {
		kind = ""
	}
	a.toUI("agent", agent.Event{Type: "finished", ID: o.ID, Ok: o.Good, Kind: kind})
	a.saveResults()
}

func (a *App) rate(id int, good bool) { // call with mu held
	if o := a.recent[id]; o != nil {
		a.results.Rate(o, good)
		a.saveResults()
	}
}
