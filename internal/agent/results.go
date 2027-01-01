package agent

import "fmt"

// Tally is how one model has done on one kind of task. It holds counts only.
type Tally struct {
	Tasks int     `json:"tasks"`
	Good  int     `json:"good"`
	Cost  float64 `json:"cost"`
	Secs  float64 `json:"secs"`
}

func (t Tally) rate() float64 { return float64(t.Good) / float64(max(t.Tasks, 1)) }
func (t Tally) each() float64 { return t.Cost / float64(max(t.Tasks, 1)) }

// Results maps kind of task → model → tally.
type Results map[string]map[string]Tally

// Outcome of one finished task.
type Outcome struct {
	ID          int
	Slot, Model string
	Good        bool
	Cost, Secs  float64
}

func (r Results) Add(o Outcome) {
	if r[o.Slot] == nil {
		r[o.Slot] = map[string]Tally{}
	}
	t := r[o.Slot][o.Model]
	t.Tasks, t.Cost, t.Secs = t.Tasks+1, t.Cost+o.Cost, t.Secs+o.Secs
	if o.Good {
		t.Good++
	}
	r[o.Slot][o.Model] = t
}

// Rate corrects an outcome once the user says whether it worked.
func (r Results) Rate(o *Outcome, good bool) {
	t, ok := r[o.Slot][o.Model]
	if !ok || o.Good == good {
		return
	}
	t.Good += map[bool]int{true: 1, false: -1}[good]
	r[o.Slot][o.Model], o.Good = t, good
}

// Tip is a better model for a kind of task, going by the user's own results.
type Tip struct {
	Slot  string `json:"slot"`
	Model string `json:"model"`
	Why   string `json:"why"`
}

const enough = 5 // tasks before a model is judged

func (r Results) Tip(slot, now, strongest string) (best Tip, ok bool) {
	cur := r[slot][now]
	if cur.Tasks < enough {
		return
	}
	score := 0.0
	for m, t := range r[slot] {
		if m == now || t.Tasks < enough {
			continue
		}
		gain, cheaper := t.rate()-cur.rate(), 0.0
		if cur.each() > 0 {
			cheaper = 1 - t.each()/cur.each()
		}
		switch {
		case gain >= .15 && gain+1 > score:
			score = gain + 1
			best = Tip{slot, m, fmt.Sprintf("worked %d of %d times for you, against %d of %d", t.Good, t.Tasks, cur.Good, cur.Tasks)}
		case gain > -.05 && cheaper >= .3 && cheaper > score:
			score = cheaper
			best = Tip{slot, m, fmt.Sprintf("did about as well for you and cost %.0f%% less per task", cheaper*100)}
		}
	}
	if score == 0 && cur.rate() < .6 && strongest != now && r[slot][strongest].Tasks < enough {
		return Tip{slot, strongest, fmt.Sprintf("the current model worked only %d of %d times; this stronger one is worth a try", cur.Good, cur.Tasks)}, true
	}
	return best, score > 0
}

// kind guesses the kind of task from what was done, when no router named it.
func kind(tools map[string]int) string {
	act := tools["click"] + tools["type_text"] + tools["select_option"] + tools["press_key"]
	switch {
	case tools["screenshot"]+tools["click_at"] > 2 && tools["click_at"] >= act:
		return "vision"
	case act > 0 || tools["run_command"] > 0:
		return "browse"
	case tools["look_up"]+tools["web_search"]+tools["read_page"]+tools["open_tab"] >= 3:
		return "research"
	}
	return "quick"
}
