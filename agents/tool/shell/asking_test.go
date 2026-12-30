package shell

import (
	"testing"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/lib/pty"
)

func TestWhatAsksForASecret(t *testing.T) {
	t.Parallel()
	asks := map[string][]string{
		"en-US": {"Password:", "[sudo] password for me:", "[sudo] password for me: ***", "Enter passphrase for key '/home/me/.ssh/id_ed25519':", "Enter PEM pass phrase:", "Enter PIN:", "PIN (4-6 digits)?", "Verification code:", "Enter your one-time CODE >", "OTP:", "user@host's password:", "passcode"},
		"de":    {"[sudo] Passwort für ich:", "Kennwort:", "Einmalpasswort:", "PIN eingeben:", "Bestätigungscode:", "Sicherheitscode:", "Code:"},
		"es":    {"[sudo] contraseña para yo:", "Contrasena:", "Clave:", "Frase de paso:", "Introduzca el PIN:", "Código de verificación:"},
		"fr":    {"[sudo] Mot de passe de moi :", "Phrase secrète :", "Phrase de passe :", "Code PIN :", "Code de vérification :"},
		"it":    {"[sudo] password di io:", "Parola d’ordine:", "Frase segreta:", "Inserire il PIN:", "Codice di verifica:"},
		"nl":    {"[sudo] wachtwoord voor ik:", "Wachtzin:", "Pincode:", "Voer de PIN in:", "Verificatiecode:", "Code:"},
		"pt":    {"[sudo] palavra-passe para eu:", "Senha:", "Frase-passe:", "Introduza o PIN:", "Código de verificação:"},
	}
	languages, err := locale.Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range languages {
		if len(asks[lang.String()]) == 0 {
			t.Errorf("nothing is asked in %s", lang)
		}
	}
	for lang, lines := range asks {
		for _, line := range lines {
			if !asksSecret(line) {
				t.Errorf("%s: %q asks for no secret", lang, line)
			}
		}
	}
	for _, line := range []string{
		"", ">>>", "...", "$", "postgres=#", "(gdb)", "sqlite>", "Name?", "Continue? [y/N]",
		"me@host:~/code$", "[me@host code]$", "root@host:/srv/code#", "host%", "~/code>", "code/lys >",
		"spinning:", "Pinned:", "decode:", "Unicode:", "pin_count:", "Enclave:", "desenha:", "zip code/postal",
	} {
		if asksSecret(line) {
			t.Errorf("%q asks for a secret", line)
		}
	}
}

func TestWhoMayType(t *testing.T) {
	t.Parallel()
	const repl, prompt = ">>>", "Password:"
	for _, tc := range []struct {
		name  string
		in    pty.Input
		wrote string
		said  []string
		want  asking
	}{
		{"it shows", pty.Input{Echoes: true, Lines: true}, prompt, nil, asksOpenly},
		{"it shows each key", pty.Input{Echoes: true}, prompt, nil, asksOpenly},
		{"it hides a line", pty.Input{Lines: true}, prompt, nil, isSecret},
		{"it hides a line and says nothing", pty.Input{Lines: true}, "", nil, isSecret},
		{"it hides a line, whatever the user said", pty.Input{Lines: true}, prompt, []string{prompt}, isSecret},
		{"it edits a line", pty.Input{}, repl, nil, asksOpenly},
		{"it asks by keys", pty.Input{}, prompt, nil, seemsSecret},
		{"it asked before", pty.Input{}, prompt + "\r\n" + repl, nil, asksOpenly},
		{"the user said it is none", pty.Input{}, prompt + " x", []string{prompt}, asksOpenly},
		{"the user said so of another", pty.Input{}, prompt, []string{"PIN:"}, seemsSecret},
	} {
		j := &job{output: &output{}, harmless: tc.said}
		if _, err := j.output.Write([]byte(tc.wrote)); err != nil {
			t.Fatal(err)
		}
		if got := (&shell{}).asks(j, tc.in); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}
