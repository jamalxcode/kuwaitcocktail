package agent

import "testing"

func TestAbout(t *testing.T) {
	text, good := about("Ember is a [fast](https://x.example/a) model.\n\nIt is suited for `coding` agents.")
	if text != "Ember is a fast model. It is suited for coding agents." || good != "coding, agents and browsing, quick and cheap jobs" {
		t.Fatal(text, "|", good)
	}
	if _, good := about("This model always redirects to the latest Grok model from xAI."); good != "" {
		t.Fatal("nothing is claimed that is not said", good)
	}
}
