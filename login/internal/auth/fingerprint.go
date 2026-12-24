package auth

import (
	"sync"

	"github.com/stubbedev/lys/lib/pam"
)

type Scanner func(user string) (matched <-chan struct{}, halt func())

type FingerprintServices struct {
	Typed, Fingerprint string
}

func AuthenticateOrFingerprint(services FingerprintServices, user string, ask AskUntil, scan Scanner) (*Login, error) {
	return systemLogins().orFingerprint(services, user, ask, scan)
}

func (ls logins) orFingerprint(services FingerprintServices, user string, ask AskUntil, scan Scanner) (*Login, error) {
	matched, halt := scan(user)
	halted := make(chan struct{})
	stop := sync.OnceFunc(func() {
		go func() {
			halt()
			close(halted)
		}()
	})
	defer func() {
		stop()
		<-halted
	}()
	password, ok := ask(Prompt{Kind: PromptSecret, Text: pam.PasswordPrompt}, matched)
	if !ok {
		select {
		case <-matched:
			return ls.passwordless(services.Fingerprint, user)
		default:
			return nil, ErrCancelled
		}
	}
	stop()
	typed := &password
	return authenticate(ls.pam, services.Typed, user, &pamConversation{ask: func(p Prompt) (string, bool) {
		if typed == nil || !p.WantsInput() {
			return ask(p, nil)
		}
		answer := *typed
		typed = nil
		return answer, true
	}})
}
