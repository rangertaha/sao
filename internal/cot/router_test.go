package cot

import "testing"

func TestRouterRoute(t *testing.T) {
	t.Parallel()

	subs := NewSubscriptions()
	ch := make(chan Event, 1)
	subs.Add(Subscription{ID: "all", Sink: ch})

	router := NewRouter(subs)
	delivered := router.Route(Event{UID: "A-1", Type: "a-f-G-U-C"})
	if delivered != 1 {
		t.Fatalf("expected delivered=1, got %d", delivered)
	}
	if router.DeliveredCount() != 1 {
		t.Fatalf("expected delivered count 1, got %d", router.DeliveredCount())
	}
}

func TestRouterDropsWhenSinkFull(t *testing.T) {
	t.Parallel()

	subs := NewSubscriptions()
	full := make(chan Event) // unbuffered with no reader: always drops
	subs.Add(Subscription{ID: "slow", Sink: full})

	router := NewRouter(subs)
	if delivered := router.Route(Event{UID: "A-1", Type: "a-f"}); delivered != 0 {
		t.Fatalf("expected delivered=0, got %d", delivered)
	}
	if router.DroppedCount() != 1 {
		t.Fatalf("expected dropped count 1, got %d", router.DroppedCount())
	}
}

func TestRouterNilSubscriptions(t *testing.T) {
	t.Parallel()

	router := NewRouter(nil)
	if delivered := router.Route(Event{UID: "A-1", Type: "a-f"}); delivered != 0 {
		t.Fatalf("expected delivered=0, got %d", delivered)
	}
}

func TestSubscriptionFilterAndRemove(t *testing.T) {
	t.Parallel()

	subs := NewSubscriptions()
	friendly := make(chan Event, 2)
	hostile := make(chan Event, 2)
	subs.Add(Subscription{
		ID:     "friendly-only",
		Sink:   friendly,
		Filter: func(evt Event) bool { return evt.Type == "a-f-G" },
	})
	subs.Add(Subscription{
		ID:     "hostile-only",
		Sink:   hostile,
		Filter: func(evt Event) bool { return evt.Type == "a-h-G" },
	})

	router := NewRouter(subs)
	if delivered := router.Route(Event{UID: "A-1", Type: "a-f-G"}); delivered != 1 {
		t.Fatalf("expected filtered delivery of 1, got %d", delivered)
	}
	if len(hostile) != 0 {
		t.Fatal("hostile subscription should not have received friendly event")
	}

	subs.Remove("friendly-only")
	if delivered := router.Route(Event{UID: "A-2", Type: "a-f-G"}); delivered != 0 {
		t.Fatalf("expected 0 after removal, got %d", delivered)
	}
}
