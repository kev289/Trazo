package alerts

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeChecker records what the worker asks for. Expand turns a scope without
// a site into two sites; SweepCandidates hands out the queued batches.
type fakeChecker struct {
	mu        sync.Mutex
	evaluated []Scope
	siteA     uuid.UUID
	siteB     uuid.UUID
	batches   [][]Scope
	sweeps    int
	event     *Event
}

func (f *fakeChecker) Evaluate(_ context.Context, orgID, productID, siteID uuid.UUID) (*Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.evaluated = append(f.evaluated, Scope{OrgID: orgID, ProductID: &productID, SiteID: &siteID})
	return f.event, nil
}

func (f *fakeChecker) Expand(_ context.Context, s Scope) ([]Scope, error) {
	if s.exact() {
		return []Scope{s}, nil
	}
	return []Scope{
		{OrgID: s.OrgID, ProductID: s.ProductID, SiteID: &f.siteA},
		{OrgID: s.OrgID, ProductID: s.ProductID, SiteID: &f.siteB},
	}, nil
}

func (f *fakeChecker) SweepCandidates(context.Context, *uuid.UUID, int32) ([]Scope, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sweeps++
	if len(f.batches) == 0 {
		return nil, nil
	}
	b := f.batches[0]
	f.batches = f.batches[1:]
	return b, nil
}

func (f *fakeChecker) count() (evaluated, sweeps int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.evaluated), f.sweeps
}

func ptr(id uuid.UUID) *uuid.UUID { return &id }

// waitFor polls cond for up to two seconds.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// runWorker starts Run and stops it (and waits for it) when the test ends.
func runWorker(t *testing.T, w *Worker) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { w.Run(ctx) })
	t.Cleanup(func() { cancel(); wg.Wait() })
}

// TestWorkerGathersRepeatedSignals: ten notifications of the same product at
// the same site, inside the debounce window, are checked once.
func TestWorkerGathersRepeatedSignals(t *testing.T) {
	f := &fakeChecker{}
	w := NewWorker(f, nil, Config{SweepEvery: -1, Debounce: 20 * time.Millisecond})
	runWorker(t, w)
	waitFor(t, func() bool { _, s := f.count(); return s == 1 }) // the startup sweep

	org, product, site := uuid.New(), uuid.New(), uuid.New()
	for range 10 {
		// New pointers every time, as the listener makes them.
		w.Signal(Scope{OrgID: org, ProductID: ptr(product), SiteID: ptr(site)})
	}
	waitFor(t, func() bool { n, _ := f.count(); return n >= 1 })
	time.Sleep(50 * time.Millisecond)
	if n, _ := f.count(); n != 1 {
		t.Fatalf("expected 1 check, got %d", n)
	}
}

// TestWorkerExpandsScopeWithoutSite: a product's default minimum changed, so
// every site of the product is checked.
func TestWorkerExpandsScopeWithoutSite(t *testing.T) {
	f := &fakeChecker{siteA: uuid.New(), siteB: uuid.New()}
	w := NewWorker(f, nil, Config{SweepEvery: -1, Debounce: time.Millisecond})
	runWorker(t, w)

	w.Signal(Scope{OrgID: uuid.New(), ProductID: ptr(uuid.New())})
	waitFor(t, func() bool { n, _ := f.count(); return n == 2 })
}

// TestWorkerSweepsWhenTheQueueIsFull: a notification that does not fit is not
// lost; the worker sweeps instead.
func TestWorkerSweepsWhenTheQueueIsFull(t *testing.T) {
	f := &fakeChecker{}
	w := NewWorker(f, nil, Config{SweepEvery: -1, QueueSize: 1})
	s := Scope{OrgID: uuid.New(), ProductID: ptr(uuid.New()), SiteID: ptr(uuid.New())}
	w.Signal(s) // fills the queue (Run is not running yet)
	w.Signal(s) // does not fit: asks for a sweep

	select {
	case <-w.sweepNow:
	default:
		t.Fatal("a full queue should ask for a sweep")
	}
}

// TestSweepGoesOnWhileBatchesAreFull: a full batch means there may be more,
// so the sweep asks again until a short batch comes.
func TestSweepGoesOnWhileBatchesAreFull(t *testing.T) {
	full := make([]Scope, sweepBatch)
	for i := range full {
		full[i] = Scope{OrgID: uuid.New(), ProductID: ptr(uuid.New()), SiteID: ptr(uuid.New())}
	}
	short := full[:3]
	f := &fakeChecker{batches: [][]Scope{full, short}}
	w := NewWorker(f, nil, Config{})

	n, err := w.Sweep(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n != sweepBatch+3 {
		t.Fatalf("expected %d checks, got %d", sweepBatch+3, n)
	}
	if _, sweeps := f.count(); sweeps != 2 {
		t.Fatalf("expected 2 batches, got %d", sweeps)
	}
}

// TestNotifierGetsEveryChange: each change the repo reports reaches the notifier.
func TestNotifierGetsEveryChange(t *testing.T) {
	f := &fakeChecker{event: &Event{Type: EventOpened}}
	var got []Event
	w := NewWorker(f, NotifierFunc(func(_ context.Context, e Event) { got = append(got, e) }), Config{})

	err := w.Check(context.Background(), Scope{OrgID: uuid.New(), ProductID: ptr(uuid.New()), SiteID: ptr(uuid.New())})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Type != EventOpened {
		t.Fatalf("expected one opened event, got %v", got)
	}
}
