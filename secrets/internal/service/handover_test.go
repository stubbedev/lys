package service

import (
	"slices"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/secrets/secretbus"
)

func lockedStallLogin(t *testing.T) *stallFixture {
	t.Helper()
	f := newStallFixture(t)
	if err := f.svc.UnlockLogin([]byte(loginPassword)); err != nil {
		t.Fatal(err)
	}
	f.svc.LockCollections()
	return f
}

func (f *stallFixture) promptLoginUnlock(t *testing.T) func() (bool, []dbus.ObjectPath) {
	t.Helper()
	conn := f.bus.Conn(t)
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := conn.Object(secretbus.BusName, secretbus.ServicePath).Call(secretbus.ServiceInterface+".Unlock", 0, []dbus.ObjectPath{collectionPath(LoginID)}).Store(&unlocked, &prompt); err != nil || prompt == secretbus.NoObject {
		t.Fatalf("Unlock(login) = %v, %q, %v; want a prompt", unlocked, prompt, err)
	}
	completed := watchCompleted(t, f.fixture, prompt)
	if err := conn.Object(secretbus.BusName, prompt).Call(secretbus.PromptInterface+".Prompt", 0, "").Err; err != nil {
		t.Fatal(err)
	}
	return completed
}

func requireUnlockedThroughPrompt(t *testing.T, f *stallFixture, completed func() (bool, []dbus.ObjectPath)) {
	t.Helper()
	dismissed, paths := completed()
	if dismissed || !slices.Contains(paths, collectionPath(LoginID)) {
		t.Errorf("the prompt completed dismissed=%v with %v, want the login collection unlocked", dismissed, paths)
	}
	if f.loginLocked() {
		t.Error("the login collection is still locked")
	}
}

func TestAnOpenPasswordDialogGivesWayToTheLoginPassword(t *testing.T) {
	f := lockedStallLogin(t)
	dialogs := f.prompter.holdDialogs()
	completed := f.promptLoginUnlock(t)
	d := waittest.For(t, dialogs, "the password dialog")
	if err := f.svc.UnlockLogin([]byte(loginPassword)); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, d.ctx.Done(), "the dialog to be taken down")
	requireUnlockedThroughPrompt(t, f, completed)
}

func TestAWrongLoginPasswordLeavesThePasswordDialogOpen(t *testing.T) {
	f := lockedStallLogin(t)
	dialogs := f.prompter.holdDialogs()
	completed := f.promptLoginUnlock(t)
	d := waittest.For(t, dialogs, "the password dialog")
	if err := f.svc.UnlockLogin([]byte("wrong")); err == nil {
		t.Fatal("a wrong login password unlocked the login collection")
	}
	if err := d.ctx.Err(); err != nil {
		t.Fatalf("a wrong login password took the dialog down: %v", err)
	}
	d.answer <- loginPassword
	requireUnlockedThroughPrompt(t, f, completed)
}

func TestAPromptWaitsForTheLoginUnlockInFlightInsteadOfAsking(t *testing.T) {
	f := lockedStallLogin(t)
	f.prompter.holdDialogs()
	f.blockStretch.Store(true)
	unlocked := make(chan error, 1)
	go func() { unlocked <- f.svc.UnlockLogin([]byte(loginPassword)) }()
	f.kdf.reached(t, "the login unlock's KDF")
	completed := f.promptLoginUnlock(t)
	close(f.kdf.release)
	if err := finished(t, "the login unlock", unlocked); err != nil {
		t.Fatal(err)
	}
	requireUnlockedThroughPrompt(t, f, completed)
	if asked := f.prompter.log(); len(asked) != 0 {
		t.Errorf("asked %v while the login password was unlocking it", asked)
	}
}

func TestAPromptAsksOnceTheLoginUnlockInFlightFails(t *testing.T) {
	f := lockedStallLogin(t)
	dialogs := f.prompter.holdDialogs()
	f.blockStretch.Store(true)
	unlocked := make(chan error, 1)
	go func() { unlocked <- f.svc.UnlockLogin([]byte("wrong")) }()
	f.kdf.reached(t, "the login unlock's KDF")
	completed := f.promptLoginUnlock(t)
	close(f.kdf.release)
	if err := finished(t, "the login unlock", unlocked); err == nil {
		t.Fatal("a wrong login password unlocked the login collection")
	}
	d := waittest.For(t, dialogs, "the password dialog")
	d.answer <- loginPassword
	requireUnlockedThroughPrompt(t, f, completed)
}
