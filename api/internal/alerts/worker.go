// The background worker: it checks the products that a notification names,
// and every few minutes sweeps everything as a safety net.
package alerts

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
)

// Defaults of Config.
const (
	DefaultSweepEvery = 5 * time.Minute
	DefaultDebounce   = 100 * time.Millisecond
	DefaultQueueSize  = 1024
	sweepBatch        = 500
	maxSweepBatches   = 100 // one sweep checks at most 50,000 pairs; the next one goes on
)

// Config tunes the worker. A zero value means the default.
type Config struct {
	// SweepEvery is how often everything is checked again. Negative turns the
	// periodic sweep off (the sweep at startup and RequestSweep still work).
	SweepEvery time.Duration
	// Debounce is how long the worker gathers notifications before checking
	// them, so a burst of movements of the same product is checked once.
	Debounce time.Duration
	// QueueSize is how many notifications can wait. When the queue is full the
	// worker drops the notification and sweeps instead, so nothing is missed.
	QueueSize int
}

// checker is what the worker needs from the repo (an interface so the unit
// tests can use a fake one).
type checker interface {
	Evaluate(ctx context.Context, orgID, productID, siteID uuid.UUID) (*Event, error)
	Expand(ctx context.Context, s Scope) ([]Scope, error)
	SweepCandidates(ctx context.Context, orgID *uuid.UUID, limit int32) ([]Scope, error)
}

// Worker checks alerts in one goroutine (Run).
type Worker struct {
	store    checker
	notifier Notifier
	cfg      Config
	signals  chan Scope
	sweepNow chan struct{}
}

func NewWorker(store checker, notifier Notifier, cfg Config) *Worker {
	if notifier == nil {
		notifier = NopNotifier{}
	}
	if cfg.SweepEvery == 0 {
		cfg.SweepEvery = DefaultSweepEvery
	}
	if cfg.Debounce <= 0 {
		cfg.Debounce = DefaultDebounce
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = DefaultQueueSize
	}
	return &Worker{
		store:    store,
		notifier: notifier,
		cfg:      cfg,
		signals:  make(chan Scope, cfg.QueueSize),
		sweepNow: make(chan struct{}, 1),
	}
}

// Signal queues a scope to be checked. It never blocks: if the queue is full,
// it asks for a sweep instead, which covers the dropped scope too.
func (w *Worker) Signal(s Scope) {
	select {
	case w.signals <- s:
	default:
		w.RequestSweep()
	}
}

// RequestSweep asks Run to sweep as soon as it can. Several requests before
// the sweep starts become one.
func (w *Worker) RequestSweep() {
	select {
	case w.sweepNow <- struct{}{}:
	default:
	}
}

// Run checks the queued scopes and sweeps from time to time, until ctx is
// canceled. It sweeps once at startup, for whatever changed while the API
// was down.
func (w *Worker) Run(ctx context.Context) {
	w.sweep(ctx, nil)

	var tick <-chan time.Time
	if w.cfg.SweepEvery > 0 {
		ticker := time.NewTicker(w.cfg.SweepEvery)
		defer ticker.Stop()
		tick = ticker.C
	}

	// pending gathers the scopes until the debounce timer fires. A map, so
	// ten notifications of the same product + site become one check.
	pending := map[scopeKey]Scope{}
	var flush <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			return
		case s := <-w.signals:
			pending[keyOf(s)] = s
			if flush == nil {
				flush = time.After(w.cfg.Debounce)
			}
		case <-flush:
			for _, s := range pending {
				if ctx.Err() != nil {
					return
				}
				if err := w.Check(ctx, s); err != nil {
					log.Printf("alerts: checking %+v: %v", s, err)
				}
			}
			pending = map[scopeKey]Scope{}
			flush = nil
		case <-w.sweepNow:
			w.sweep(ctx, nil)
		case <-tick:
			w.sweep(ctx, nil)
		}
	}
}

// Check checks every product + site in the scope now and tells the notifier
// about each change.
func (w *Worker) Check(ctx context.Context, s Scope) error {
	pairs, err := w.store.Expand(ctx, s)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if err := w.evaluate(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// Sweep checks every product + site whose alert does not match its stock.
// orgID nil = every organization. It returns how many pairs it checked.
func (w *Worker) Sweep(ctx context.Context, orgID *uuid.UUID) (int, error) {
	checked := 0
	for range maxSweepBatches {
		pairs, err := w.store.SweepCandidates(ctx, orgID, sweepBatch)
		if err != nil {
			return checked, err
		}
		for _, p := range pairs {
			if err := w.evaluate(ctx, p); err != nil {
				return checked, err
			}
			checked++
		}
		// A short batch means there is nothing else out of place.
		if len(pairs) < sweepBatch {
			return checked, nil
		}
	}
	return checked, nil
}

func (w *Worker) sweep(ctx context.Context, orgID *uuid.UUID) {
	n, err := w.Sweep(ctx, orgID)
	if err != nil && ctx.Err() == nil {
		log.Printf("alerts: sweep: %v", err)
	}
	if n > 0 {
		log.Printf("alerts: sweep fixed %d product(s) at a site", n)
	}
}

func (w *Worker) evaluate(ctx context.Context, s Scope) error {
	event, err := w.store.Evaluate(ctx, s.OrgID, *s.ProductID, *s.SiteID)
	if err != nil {
		return err
	}
	if event != nil {
		w.notifier.AlertChanged(ctx, *event)
	}
	return nil
}

// scopeKey is a Scope by value. Scope itself has pointers, and two pointers
// to the same id are different map keys.
type scopeKey struct {
	org, product, site uuid.UUID // uuid.Nil = every product, or every site
}

func keyOf(s Scope) scopeKey {
	k := scopeKey{org: s.OrgID}
	if s.ProductID != nil {
		k.product = *s.ProductID
	}
	if s.SiteID != nil {
		k.site = *s.SiteID
	}
	return k
}
