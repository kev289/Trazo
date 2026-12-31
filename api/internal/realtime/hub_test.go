package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Unit tests of the hub: no network, no database. They check who gets each
// event and what happens to a slow screen.

func subscribe(t *testing.T, h *Hub, org uuid.UUID, site *uuid.UUID) *Subscriber {
	t.Helper()
	s, err := h.Subscribe(org, site)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Unsubscribe(s) })
	return s
}

// receive reads one message or fails if none arrives soon.
func receive(t *testing.T, s *Subscriber) message {
	t.Helper()
	select {
	case raw := <-s.Messages():
		var m struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("the message is not JSON: %s", raw)
		}
		return message{Type: m.Type, Data: string(m.Data)}
	case <-time.After(time.Second):
		t.Fatal("no message arrived")
		return message{}
	}
}

func expectNothing(t *testing.T, s *Subscriber) {
	t.Helper()
	select {
	case raw := <-s.Messages():
		t.Fatalf("expected no message, got %s", raw)
	default:
	}
}

func TestPublishReachesEverySubscriberOfTheOrganization(t *testing.T) {
	h := NewHub(0)
	org := uuid.New()
	a, b := subscribe(t, h, org, nil), subscribe(t, h, org, nil)

	if err := h.Publish(context.Background(), Event{OrgID: org, Type: "stock.changed", Data: map[string]int{"n": 1}}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Subscriber{a, b} {
		m := receive(t, s)
		if m.Type != "stock.changed" || m.Data != `{"n":1}` {
			t.Fatalf("unexpected message %+v", m)
		}
	}
}

func TestPublishNeverCrossesOrganizations(t *testing.T) {
	h := NewHub(0)
	orgA, orgB := uuid.New(), uuid.New()
	inA, inB := subscribe(t, h, orgA, nil), subscribe(t, h, orgB, nil)

	h.Publish(context.Background(), Event{OrgID: orgA, Type: "stock.changed"})

	receive(t, inA)
	expectNothing(t, inB)
}

func TestSiteScopedEventsReachTheirSiteAndAdminsOnly(t *testing.T) {
	h := NewHub(0)
	org, site1, site2 := uuid.New(), uuid.New(), uuid.New()
	admin := subscribe(t, h, org, nil)
	op1 := subscribe(t, h, org, &site1)
	op2 := subscribe(t, h, org, &site2)

	h.Publish(context.Background(), Event{OrgID: org, Type: "test.site", SiteIDs: []uuid.UUID{site1}})
	receive(t, admin)
	receive(t, op1)
	expectNothing(t, op2)

	// Without SiteIDs, everyone in the organization gets it.
	h.Publish(context.Background(), Event{OrgID: org, Type: "test.org"})
	for _, s := range []*Subscriber{admin, op1, op2} {
		receive(t, s)
	}
}

func TestSlowSubscriberIsDroppedWithoutBlockingTheOthers(t *testing.T) {
	h := NewHub(2)
	org := uuid.New()
	slow, fast := subscribe(t, h, org, nil), subscribe(t, h, org, nil)

	// The fast one reads everything; the slow one never reads.
	for i := range 5 {
		done := make(chan struct{})
		go func() {
			h.Publish(context.Background(), Event{OrgID: org, Type: "n", Data: i})
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("Publish blocked on a slow subscriber")
		}
		receive(t, fast)
	}

	select {
	case <-slow.Done():
	case <-time.After(time.Second):
		t.Fatal("the slow subscriber was not dropped")
	}
	if !errors.Is(slow.Err(), ErrSlowSubscriber) {
		t.Fatalf("expected ErrSlowSubscriber, got %v", slow.Err())
	}
	select {
	case <-fast.Done():
		t.Fatal("the fast subscriber was dropped too")
	default:
	}
}

func TestCloseDropsEveryoneAndRefusesNewSubscribers(t *testing.T) {
	h := NewHub(0)
	org := uuid.New()
	a := subscribe(t, h, org, nil)

	h.Close()
	h.Close() // twice is harmless

	select {
	case <-a.Done():
	case <-time.After(time.Second):
		t.Fatal("Close did not drop the subscriber")
	}
	if !errors.Is(a.Err(), ErrHubClosed) {
		t.Fatalf("expected ErrHubClosed, got %v", a.Err())
	}
	if _, err := h.Subscribe(org, nil); !errors.Is(err, ErrHubClosed) {
		t.Fatalf("Subscribe after Close: expected ErrHubClosed, got %v", err)
	}
	if err := h.Publish(context.Background(), Event{OrgID: org}); !errors.Is(err, ErrHubClosed) {
		t.Fatalf("Publish after Close: expected ErrHubClosed, got %v", err)
	}
}

func TestUnsubscribeForgetsTheOrganizationWhenEmpty(t *testing.T) {
	h := NewHub(0)
	org := uuid.New()
	a, err := h.Subscribe(org, nil)
	if err != nil {
		t.Fatal(err)
	}
	if h.Count(org) != 1 {
		t.Fatalf("expected 1 connection, got %d", h.Count(org))
	}
	h.Unsubscribe(a)
	h.Unsubscribe(a)
	if h.Count(org) != 0 || len(h.orgs) != 0 {
		t.Fatalf("the organization is still in the hub: %v", h.orgs)
	}
}

func TestPublishWithDataThatCannotBeEncodedFails(t *testing.T) {
	h := NewHub(0)
	if err := h.Publish(context.Background(), Event{OrgID: uuid.New(), Data: make(chan int)}); err == nil {
		t.Fatal("expected an encoding error")
	}
}

// Many goroutines subscribing, publishing and leaving at once: run with -race.
func TestHubIsSafeForConcurrentUse(t *testing.T) {
	h := NewHub(4)
	org := uuid.New()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			s, err := h.Subscribe(org, nil)
			if err != nil {
				t.Error(err)
				return
			}
			for range 20 {
				h.Publish(context.Background(), Event{OrgID: org, Type: "n"})
				select {
				case <-s.Messages():
				default:
				}
			}
			h.Unsubscribe(s)
		})
	}
	wg.Wait()
	if h.Count(org) != 0 {
		t.Fatalf("connections left behind: %d", h.Count(org))
	}
}
