package shell

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/foldtext"
	"github.com/stubbedev/lys/lib/pty"
	libtext "github.com/stubbedev/lys/lib/text"
)

// maxAsking is how many characters of the last line are searched for what a
// program asks.
const maxAsking = 2000

var (
	errHidden = errors.New("the program does not show what is typed into it, so only the user may type")
	errSeems  = errors.New("the program seems to ask for a password, so only the user may type, unless they say that it asks for none")
	errShown  = errors.New("the program asks for no password any more, so none is given to it")
)

// secrets are what programs call the secrets that they ask for, in English and
// the languages of lys, as foldtext.Plain writes them.
var secrets = struct {
	// anywhere tell a secret wherever they stand, and alone only as a word.
	anywhere, alone []string
}{
	anywhere: []string{
		"password", "passwd", "passphrase", "pass phrase", "passcode",
		"passwort", "kennwort", "bestatigungscode", "sicherheitscode", "zugangscode",
		"contrasena", "frase de paso", "palabra de paso",
		"mot de passe", "phrase de passe", "phrase secrete",
		"parola d'ordine", "frase segreta",
		"wachtwoord", "wachtzin", "beveiligingscode", "toegangscode", "verificatiecode",
		"palavra-passe", "palavra passe", "frase-passe", "frase secreta",
	},
	alone: []string{"pin", "pincode", "code", "otp", "clave", "codigo", "codice", "senha"},
}

// asksSecret reports whether line, which a program wrote last, looks like a
// request for a secret. The prompt of a shell is none, whatever its folder is
// called.
func asksSecret(line string) bool {
	line = strings.ReplaceAll(foldtext.Plain(line), "’", "'")
	if strings.HasSuffix(line, "$") || strings.HasSuffix(line, "#") || strings.HasSuffix(line, "%") {
		return false
	}
	return slices.ContainsFunc(secrets.anywhere, func(word string) bool { return strings.Contains(line, word) }) ||
		slices.ContainsFunc(secrets.alone, func(word string) bool { return standsAlone(line, word) })
}

// standsAlone reports whether word is in line and no part of another word or of
// a path.
func standsAlone(line, word string) bool {
	joins := func(r rune) bool { return r == '/' || libtext.IsWordRune(r) }
	for {
		before, after, ok := strings.Cut(line, word)
		if !ok {
			return false
		}
		left, _ := utf8.DecodeLastRuneInString(before)
		right, _ := utf8.DecodeRuneInString(after)
		if !joins(left) && !joins(right) {
			return true
		}
		line = line[len(before)+1:]
	}
}

// asking is what a program that runs on a terminal asks for.
type asking uint8

const (
	// asksOpenly is anything that the model may type.
	asksOpenly asking = iota
	// seemsSecret is what reads like a secret, in a program that gets each key
	// and shows what it likes. The user can say that it is none.
	seemsSecret
	// isSecret is what the terminal does not show.
	isSecret
)

// asks is what j asks for, with its terminal treating what is typed as in says.
func (s *shell) asks(j *job, in pty.Input) asking {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case in.Echoes:
		return asksOpenly
	case in.Lines:
		return isSecret
	case asksSecret(j.output.lastLine(maxAsking)) && !j.saidHarmless():
		return seemsSecret
	}
	return asksOpenly
}

// saidHarmless reports whether the user said of what j asks that it is no
// secret. It goes for all that begins so, as what is typed shows after it.
func (j *job) saidHarmless() bool {
	line := j.output.lastLine(maxAsking)
	return slices.ContainsFunc(j.harmless, func(said string) bool { return strings.HasPrefix(line, said) })
}

// refusesModel is why the model may not type into j.
func (s *shell) refusesModel(j *job) func(pty.Input) error {
	return func(in pty.Input) error {
		switch s.asks(j, in) {
		case isSecret:
			return errHidden
		case seemsSecret:
			return errSeems
		case asksOpenly:
		}
		return nil
	}
}

// refusesSecret is why j gets no secret.
func (s *shell) refusesSecret(j *job) func(pty.Input) error {
	return func(in pty.Input) error {
		if s.asks(j, in) == asksOpenly {
			return errShown
		}
		return nil
	}
}
