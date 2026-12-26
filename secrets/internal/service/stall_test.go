package service

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/mediatype"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/secrets/control"
	"github.com/stubbedev/lys/secrets/internal/keyring"
	"github.com/stubbedev/lys/secrets/internal/lockedmem"
	"github.com/stubbedev/lys/secrets/secretbus"
)

// gate is a slow step a test decides the end of: the KDF, or a disk's fsync.
type gate struct {
	entered chan struct{}
	release chan struct{}
}

func newGate() *gate {
	return &gate{entered: make(chan struct{}, 64), release: make(chan struct{})}
}

func (g *gate) pass() {
	g.entered <- struct{}{}
	<-g.release
}

func (g *gate) reached(t *testing.T, what string) {
	t.Helper()
	waittest.For(t, g.entered, what+" to start")
}

func finished[T any](t *testing.T, what string, c <-chan T) T {
	t.Helper()
	done := false
	defer func() {
		if !done {
			buf := make([]byte, 1<<16)
			t.Logf("the goroutines while the slow step was pending:\n%s", buf[:runtime.Stack(buf, true)])
		}
	}()
	v := waittest.For(t, c, what+" to finish while the slow step was pending")
	done = true
	return v
}

type stallFixture struct {
	*fixture
	kdf          *gate
	underLock    atomic.Int32
	stretches    atomic.Int32
	blockStretch atomic.Bool
}

func newStallFixture(t *testing.T) *stallFixture {
	t.Helper()
	return newStallFixtureHandingOver(t, nil)
}

// newStallFixtureHandingOver is newStallFixture with handover as the
// service's LoginHandover.
func newStallFixtureHandingOver(t *testing.T, handover <-chan struct{}) *stallFixture {
	t.Helper()
	f := &stallFixture{fixture: &fixture{bus: dbustest.Session(t), dir: t.TempDir(), prompter: &fakePrompter{}}, kdf: newGate()}
	stretch := func(password, salt []byte, kdf keyring.KDF) ([]byte, error) {
		f.stretches.Add(1)
		if f.svc != nil && !f.svc.mu.TryLock() {
			f.underLock.Add(1)
		} else if f.svc != nil {
			f.svc.mu.Unlock()
		}
		if f.blockStretch.Load() {
			f.kdf.pass()
		}
		return keyring.Argon2id(password, salt, kdf)
	}
	svc, err := Start(f.bus.Conn(t), Config{Dir: f.dir, Derivation: keyring.Derivation{KDF: testKDF, Keys: keyring.Keys{Stretch: stretch, Memory: lockedmem.NewMemory(t.Logf)}}, Prompter: f.prompter, Now: time.Now, Proc: kernfs.Proc, Self: testSelf, Logf: t.Logf, LoginHandover: handover})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	f.svc = svc
	return f
}

// unlockErr is the error of an UnlockLogin with password, for a goroutine
// to send.
func (f *stallFixture) unlockErr(password []byte) error {
	_, err := f.svc.UnlockLogin(password)
	return err
}

func (f *stallFixture) search(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		_, _, _ = serviceMethods{f.svc}.SearchItems("", map[string]string{"a": "b"})
		close(done)
	}()
	finished(t, "SearchItems", done)
}

func TestTheKDFRunsWithoutTheLock(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.LockCollections()
	f.stretches.Store(0)
	f.blockStretch.Store(true)
	unlocked := make(chan error, 1)
	go func() { unlocked <- f.unlockErr([]byte("pw")) }()
	f.kdf.reached(t, "the unlock's KDF")
	f.search(t)
	close(f.kdf.release)
	if err := finished(t, "the unlock", unlocked); err != nil {
		t.Fatal(err)
	}
	if got := f.underLock.Load(); got != 0 {
		t.Errorf("%d KDF calls with the lock held", got)
	}
	if got := f.stretches.Load(); got != 1 {
		t.Errorf("%d KDF calls for one unlock", got)
	}
	f.svc.mu.Lock()
	locked := f.svc.colls[LoginID].kr.Locked()
	f.svc.mu.Unlock()
	if locked {
		t.Error("the collection stayed locked after a right password")
	}
}

func TestChangeLockAndFirstLoginRunTheKDFWithoutTheLock(t *testing.T) {
	f := newStallFixture(t)
	f.blockStretch.Store(true)
	first := make(chan error, 1)
	go func() { first <- f.unlockErr([]byte("pw")) }()
	f.kdf.reached(t, "the first login's KDF")
	f.search(t)
	f.kdf.release <- struct{}{}
	if err := finished(t, "the first login", first); err != nil {
		t.Fatal(err)
	}
	f.prompter.script("new")
	path, derr := serviceMethods{f.svc}.ChangeLock(collectionPath(LoginID))
	if derr != nil {
		t.Fatal(derr)
	}
	conn := f.bus.Conn(t)
	if err := conn.Object(secretbus.BusName, path).Call(secretbus.PromptInterface+".Prompt", 0, "").Err; err != nil {
		t.Fatal(err)
	}
	f.kdf.reached(t, "the new password's KDF")
	f.search(t)
	close(f.kdf.release)
	waittest.Until(t, func() bool {
		f.svc.mu.Lock()
		defer f.svc.mu.Unlock()
		return len(f.svc.prompts) == 0
	}, "the prompt to complete")
	if got := f.underLock.Load(); got != 0 {
		t.Errorf("%d KDF calls with the lock held", got)
	}
	f.svc.LockCollections()
	if _, err := f.svc.UnlockLogin([]byte("new")); err != nil {
		t.Errorf("the new password after ChangeLock: %v", err)
	}
}

func TestAWrongPasswordDuringTheKDFLeavesItLockedAndSecretsSealed(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.LockCollections()
	if _, err := f.svc.UnlockLogin([]byte("wrong")); err == nil {
		t.Fatal("a wrong password unlocked")
	}
	f.svc.mu.Lock()
	locked := f.svc.colls[LoginID].kr.Locked()
	f.svc.mu.Unlock()
	if !locked {
		t.Error("a wrong password left it unlocked")
	}
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Errorf("the right password after a wrong one: %v", err)
	}
}

func TestAConcurrentUnlockPaysForOneKDF(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	c := f.svc.colls[LoginID]
	f.svc.mu.Unlock()
	f.svc.LockCollections()
	f.stretches.Store(0)
	f.blockStretch.Store(true)
	type result struct {
		unlocked control.Unlocked
		err      error
	}
	results := make(chan result, 3)
	for range 3 {
		go func() {
			unlocked, err := f.svc.unlock(c, []byte("pw"))
			results <- result{unlocked, err}
		}()
	}
	f.kdf.reached(t, "the first unlock's KDF")
	f.search(t)
	close(f.kdf.release)
	opened := 0
	for range 3 {
		r := finished(t, "an unlock", results)
		switch {
		case r.err != nil:
			t.Error(r.err)
		case r.unlocked == control.Opened:
			opened++
		case r.unlocked != control.WasUnlocked:
			t.Errorf("an unlock did %v", r.unlocked)
		}
	}
	if opened != 1 {
		t.Errorf("%d of three unlocks at once opened the collection, want the first alone", opened)
	}
	if got := f.stretches.Load(); got != 1 {
		t.Errorf("%d KDF calls for three unlocks at once", got)
	}
}

// slowDisk replaces the service's writes with ones that wait for a gate.
func slowDisk(s *Service) (*gate, *atomic.Int32) {
	g := newGate()
	var writes atomic.Int32
	s.disk.write = func(path string, data []byte, perm os.FileMode) error {
		writes.Add(1)
		g.pass()
		return atomicfile.WriteFileDurable(path, data, perm)
	}
	return g, &writes
}

func TestAReadCompletesWhileASaveIsPendingAndTheReplyWaitsForTheDisk(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	c := f.svc.colls[LoginID]
	f.svc.mu.Unlock()
	disk, writes := slowDisk(f.svc)
	saved := make(chan error, 1)
	go func() {
		saved <- f.svc.change(c, func(kr *keyring.Collection) error {
			_, err := kr.CreateItem(keyring.NewItem{Label: "label", Attributes: map[string]string{"a": "b"}, Secret: keyring.Secret{Value: []byte("secret"), ContentType: mediatype.Text}}, f.svc.now())
			return err
		}, nothingToAnnounce)
	}()
	disk.reached(t, "the save")
	f.search(t)
	if found := f.find(t, map[string]string{"a": "b"}); len(found) != 0 {
		t.Errorf("a read during the write saw %v, a change a crash would still undo", found)
	}
	select {
	case err := <-saved:
		t.Fatalf("the change returned %v before its data reached the disk", err)
	default:
	}
	data, err := os.ReadFile(f.svc.disk.path(LoginID))
	if err != nil {
		t.Fatal(err)
	}
	before, err := keyring.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(before.IDs()); got != 0 {
		t.Fatalf("%d items on disk before the write", got)
	}
	close(disk.release)
	if err := finished(t, "the save", saved); err != nil {
		t.Fatal(err)
	}
	if got := writes.Load(); got != 1 {
		t.Errorf("%d writes for one change", got)
	}
	data, err = os.ReadFile(f.svc.disk.path(LoginID))
	if err != nil {
		t.Fatal(err)
	}
	after, err := keyring.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(after.IDs()); got != 1 {
		t.Errorf("%d items on disk when the change returned, want the new one", got)
	}
	if strings.Contains(string(data), "secret") {
		t.Error("the secret reached the disk in the clear")
	}
	if found := f.find(t, map[string]string{"a": "b"}); len(found) != 1 {
		t.Errorf("a read after the write sees %v, want the new item", found)
	}
}

// find is SearchItems's unlocked items.
func (f *stallFixture) find(t *testing.T, attrs map[string]string) []dbus.ObjectPath {
	t.Helper()
	unlocked, _, derr := serviceMethods{f.svc}.SearchItems("", attrs)
	if derr != nil {
		t.Fatal(derr)
	}
	return unlocked
}

func TestChangesToOneCollectionReachTheDiskInTheOrderTheyCommit(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	c := f.svc.colls[LoginID]
	f.svc.mu.Unlock()
	disk, _ := slowDisk(f.svc)
	done := make(chan error, 2)
	add := func(name string) {
		done <- f.svc.change(c, func(kr *keyring.Collection) error {
			_, err := kr.CreateItem(keyring.NewItem{Label: name, Attributes: map[string]string{"n": name}, Secret: keyring.Secret{Value: []byte(name), ContentType: mediatype.Text}}, f.svc.now())
			return err
		}, nothingToAnnounce)
	}
	go add("first")
	disk.reached(t, "the first write")
	go add("second")
	close(disk.release)
	for range 2 {
		if err := finished(t, "a change", done); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(f.svc.disk.path(LoginID))
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := keyring.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(onDisk.IDs()); got != 2 {
		t.Errorf("%d items on disk after two changes: one overwrote the other", got)
	}
}

func TestALockDuringAWriteLeavesTheChangeOnDiskAndTheCollectionLocked(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	c := f.svc.colls[LoginID]
	f.svc.mu.Unlock()
	disk, _ := slowDisk(f.svc)
	saved := make(chan error, 1)
	go func() {
		saved <- f.svc.change(c, func(kr *keyring.Collection) error {
			_, err := kr.CreateItem(keyring.NewItem{Label: "label", Attributes: map[string]string{"a": "b"}, Secret: keyring.Secret{Value: []byte("s"), ContentType: mediatype.Text}}, f.svc.now())
			return err
		}, nothingToAnnounce)
	}()
	disk.reached(t, "the save")
	f.svc.LockCollections()
	close(disk.release)
	if err := finished(t, "the save", saved); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	locked := c.kr.Locked()
	f.svc.mu.Unlock()
	if !locked {
		t.Fatal("a collection locked during a write came back unlocked")
	}
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	if found := f.find(t, map[string]string{"a": "b"}); len(found) != 1 {
		t.Errorf("after unlocking again the change shows as %v", found)
	}
}

func TestAnAliasSaveHoldsNoLock(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	disk, _ := slowDisk(f.svc)
	done := make(chan *dbus.Error, 1)
	go func() { done <- serviceMethods{f.svc}.SetAlias("other", collectionPath(LoginID)) }()
	disk.reached(t, "the alias save")
	f.search(t)
	if got, _ := (serviceMethods{f.svc}).ReadAlias("other"); got != secretbus.NoObject {
		t.Errorf("a read during the write sees the alias at %s, which a crash would still undo", got)
	}
	close(disk.release)
	if err := finished(t, "the alias", done); err != nil {
		t.Fatal(err)
	}
	aliases, err := f.svc.disk.loadAliases()
	if err != nil {
		t.Fatal(err)
	}
	if aliases["other"] != LoginID {
		t.Errorf("aliases on disk: %v", aliases)
	}
}

func TestADeleteWaitsForAChangeInFlightAndStaysDeleted(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	c := f.svc.colls[LoginID]
	f.svc.mu.Unlock()
	disk, _ := slowDisk(f.svc)
	saved := make(chan error, 1)
	go func() {
		saved <- f.svc.change(c, func(kr *keyring.Collection) error { return kr.SetLabel("renamed", f.svc.now()) }, nothingToAnnounce)
	}()
	disk.reached(t, "the save")
	deleted := make(chan *dbus.Error, 1)
	go func() {
		_, derr := (collectionMethods{f.svc, LoginID}).Delete()
		deleted <- derr
	}()
	close(disk.release)
	if err := finished(t, "the save", saved); err != nil {
		t.Fatal(err)
	}
	if derr := finished(t, "the delete", deleted); derr != nil {
		t.Fatal(derr)
	}
	if _, err := os.Stat(f.svc.disk.path(LoginID)); !os.IsNotExist(err) {
		t.Errorf("the file of a deleted collection: %v", err)
	}
}

func TestABlockedBusHoldsNoRead(t *testing.T) {
	f := newStallFixture(t)
	if _, err := f.svc.UnlockLogin([]byte("pw")); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	c := f.svc.colls[LoginID]
	f.svc.mu.Unlock()
	entered, release := make(chan struct{}, 1), make(chan struct{})
	var mu sync.Mutex
	var sent []string
	queue := newSignalQueue(t.Logf)
	f.svc.mu.Lock()
	f.svc.signals = queue
	f.svc.mu.Unlock()
	for _, name := range []string{"first", "second", "third"} {
		err := f.svc.change(c, func(kr *keyring.Collection) error {
			return kr.SetLabel(name, f.svc.now())
		}, func() error {
			f.svc.signals.post(func() error {
				mu.Lock()
				sent = append(sent, name)
				mu.Unlock()
				select {
				case entered <- struct{}{}:
				default:
				}
				<-release
				return nil
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	finishedSearch := make(chan struct{})
	go func() {
		f.search(t)
		close(finishedSearch)
	}()
	finished(t, "the read during a blocked Emit", finishedSearch)
	waittest.For(t, entered, "the signal to be sent")
	close(release)
	queue.drain(time.After(5 * time.Second))
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(sent, []string{"first", "second", "third"}) {
		t.Errorf("signals sent as %v, want them in order", sent)
	}
}

func TestSignalsPastTheBoundAreDroppedAndTheQueueIsBounded(t *testing.T) {
	entered, release := make(chan struct{}, 1), make(chan struct{})
	queue := newSignalQueue(t.Logf)
	queue.post(func() error {
		entered <- struct{}{}
		<-release
		return nil
	})
	<-entered
	for range 4 * maxPendingSignals {
		queue.post(func() error { return nil })
	}
	queue.mu.Lock()
	pending, dropped := len(queue.pending), queue.dropped
	queue.mu.Unlock()
	if pending != maxPendingSignals || dropped == 0 {
		t.Errorf("%d signals queued and %d dropped, want the bound of %d and the rest dropped", pending, dropped, maxPendingSignals)
	}
	close(release)
	queue.drain(time.After(5 * time.Second))
}

func TestAClosingServiceDoesNotWaitOnABlockedBus(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	queue := newSignalQueue(t.Logf)
	queue.post(func() error {
		<-release
		return nil
	})
	timeout := make(chan time.Time)
	close(timeout)
	queue.drain(timeout)
}
