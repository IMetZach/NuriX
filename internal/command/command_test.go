package command

import "testing"

func TestRegisterAndFilter(t *testing.T) {
	r := NewRegistry()
	r.Register(Command{ID: "quit", Title: "Quit", Description: "Exit the app", Category: "App", Aliases: []string{"exit", "q"}})
	r.Register(Command{ID: "connect", Title: "Connect", Description: "Connect to XMPP", Category: "Account"})

	if len(r.All()) != 2 {
		t.Fatalf("len=%d", len(r.All()))
	}

	hits := r.Filter("quit")
	if len(hits) == 0 || hits[0].ID != "quit" {
		t.Fatalf("filter quit: %+v", hits)
	}

	hits = r.Filter("xmpp")
	if len(hits) == 0 || hits[0].ID != "connect" {
		t.Fatalf("filter xmpp: %+v", hits)
	}

	r.Register(Command{ID: "quit", Title: "Quit App"})
	c, ok := r.Get("quit")
	if !ok || c.Title != "Quit App" {
		t.Fatalf("replace failed: %+v", c)
	}
}
