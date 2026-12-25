package dialogqueue

import (
	"slices"
	"strconv"
	"testing"
)

// Requests show one at a time, in arrival order; a waiting request
// dismissed is answered cancelled and never shows.
func TestQueueOrdersAndDismisses(t *testing.T) {
	var q Queue
	var log []string
	add := func(h string) {
		q.Enqueue(h, func() { log = append(log, "show "+h) }, func() { log = append(log, "cancel "+h) })
	}
	add("a")
	add("b")
	add("c")
	if !q.Showing("a") || q.Showing("b") || q.Len() != 2 {
		t.Fatalf("showing a: %v, waiting %d", q.Showing("a"), q.Len())
	}
	if q.Dismiss("b") || q.Dismiss("") || q.Dismiss("zzz") {
		t.Error("a waiting, empty or unknown handle reported as showing")
	}
	if !q.Dismiss("a") {
		t.Error("the showing request was not reported as showing")
	}
	q.Done()
	q.Done()
	q.Done()
	if want := []string{"show a", "cancel b", "show c"}; !slices.Equal(log, want) {
		t.Errorf("log = %q, want %q", log, want)
	}
	if q.Showing("c") || q.Len() != 0 {
		t.Error("the queue did not drain")
	}
	add("d")
	if !q.Showing("d") {
		t.Error("a request into an idle queue did not show at once")
	}
}

func TestCancelWaitingAnswersEveryWaitingRequestInOrder(t *testing.T) {
	var q Queue
	var log []string
	for _, h := range []string{"a", "b", "c"} {
		q.Enqueue(h, func() { log = append(log, "show "+h) }, func() { log = append(log, "cancel "+h) })
	}
	q.CancelWaiting()
	if want := []string{"show a", "cancel b", "cancel c"}; !slices.Equal(log, want) {
		t.Errorf("log = %q, want %q", log, want)
	}
	if q.Len() != 0 || !q.Showing("a") {
		t.Errorf("after CancelWaiting %d wait and a shows %v, want none waiting and a still showing", q.Len(), q.Showing("a"))
	}
}

// A request dismissed before it comes is answered cancelled when it
// comes and never shows; the dismissal is spent on it, and touches no
// other request.
func TestARequestDismissedBeforeItComesNeverShows(t *testing.T) {
	var q Queue
	var log []string
	add := func(h string) {
		q.Enqueue(h, func() { log = append(log, "show "+h) }, func() { log = append(log, "cancel "+h) })
	}
	if q.Dismiss("/r/early") || q.Dismiss("") {
		t.Fatal("a handle no request has reported as showing")
	}
	add("")
	add("/r/other")
	q.Done()
	q.Done()
	add("/r/early")
	if q.Showing("/r/early") || q.Len() != 0 {
		t.Fatalf("the request dismissed early shows (%v) or waits (%d)", q.Showing("/r/early"), q.Len())
	}
	add("/r/early")
	if want := []string{"show ", "show /r/other", "cancel /r/early", "show /r/early"}; !slices.Equal(log, want) {
		t.Errorf("log = %q, want %q", log, want)
	}
}

// The queue remembers the latest earlyDismissals early dismissals only.
func TestEarlyDismissalsAreBounded(t *testing.T) {
	var q Queue
	for i := range earlyDismissals + 1 {
		q.Dismiss("/r/" + strconv.Itoa(i))
	}
	shown := map[string]bool{}
	for _, h := range []string{"/r/0", "/r/1", "/r/" + strconv.Itoa(earlyDismissals)} {
		q.Enqueue(h, func() { shown[h] = true }, func() {})
		q.Done()
	}
	if !shown["/r/0"] || shown["/r/1"] || shown["/r/"+strconv.Itoa(earlyDismissals)] {
		t.Errorf("shown = %v, want only the oldest dismissal forgotten", shown)
	}
}
