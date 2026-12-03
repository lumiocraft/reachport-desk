package main

import (
	"sync"
	"time"
)

// Event is one line in the panel's activity list. It is deliberately plain: a
// time, a kind, and one sentence a person can read without knowing the code.
type Event struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"` // ok | info | warn | error
	Text string    `json:"text"`
}

// Activity is a small in-memory log. The file log keeps everything; this keeps
// what the panel shows, so the panel never has to read or parse a log file.
type Activity struct {
	mu   sync.Mutex
	ev   []Event
	max  int
	last time.Time
}

func newActivity(max int) *Activity { return &Activity{max: max} }

func (a *Activity) Add(kind, text string) { a.AddAt(kind, text, time.Now()) }

// AddAt is Add with an explicit time, used by the demo so its history reads like
// a real session instead of one burst.
func (a *Activity) AddAt(kind, text string, at time.Time) {
	if text == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ev = append(a.ev, Event{At: at, Kind: kind, Text: text})
	if len(a.ev) > a.max {
		a.ev = a.ev[len(a.ev)-a.max:]
	}
	a.last = time.Now()
}

// List returns the newest events first.
func (a *Activity) List() []Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Event, 0, len(a.ev))
	for i := len(a.ev) - 1; i >= 0; i-- {
		out = append(out, a.ev[i])
	}
	return out
}
