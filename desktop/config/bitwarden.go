package config

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/jsontype"
	"github.com/stubbedev/lys/lib/vaultserver"
)

// BitwardenServer is where the account lives, resolved at load so a
// mistyped URL is a diagnostic for its field.
//
// A Bitwarden server: `bitwarden.com`, `bitwarden.eu`, or a self-hosted
// server's (or Vaultwarden's) base URL, e.g. `https://vault.example.com`.
type BitwardenServer struct {
	src    string
	server vaultserver.Server
}

// ParseBitwardenServer resolves one server setting.
func ParseBitwardenServer(s string) (BitwardenServer, error) {
	server, err := vaultserver.ParseServer(s)
	if err != nil {
		return BitwardenServer{}, err
	}
	return BitwardenServer{src: s, server: server}, nil
}

// mustBitwardenServer builds a schema-default server; a bad literal
// panics at init.
func mustBitwardenServer(s string) BitwardenServer {
	b, err := ParseBitwardenServer(s)
	if err != nil {
		panic(err)
	}
	return b
}

// String is the setting as written.
func (b BitwardenServer) String() string { return b.src }

// Server is the parsed server.
func (b BitwardenServer) Server() vaultserver.Server { return b.server }

// UnmarshalConfig implements Unmarshaler.
func (b *BitwardenServer) UnmarshalConfig(v any) error {
	s, ok := v.(string)
	if !ok {
		return invalidType(v, "a string")
	}
	parsed, err := ParseBitwardenServer(s)
	if err != nil {
		return err
	}
	*b = parsed
	return nil
}

// MarshalConfig implements Marshaler.
func (b BitwardenServer) MarshalConfig() any { return b.src }

func (BitwardenServer) configSchema(*schemaGen) Schema {
	return Schema{Type: jsontype.String, Description: typeDoc(typeOf[BitwardenServer]())}
}

// BitwardenConfig is the `modules.bitwarden` section.
//
// Bitwarden vault: the bar shows whether it is locked; the dropdown logs
// in, unlocks, searches the vault and copies an item's username,
// password or one-time code.
//
// The vault stays open in lys-secrets, which locks it after
// `--vault-lock-after` and syncs it every `--vault-sync-interval`. The
// clipboard history does not keep what you copy from it.
//
// ```sh
// lysctl launcher -show vault    # search the open vault
// lysctl vault lock
// lysctl vault sync
// ```
//
// In the launcher, Enter copies an item's password, or its first field, and
// Shift+Enter lists its fields. A protected item asks for the master
// password again.
//
// The dropdown's shuffle button makes a password or passphrase from the
// `generator-passwords` and `generator-passphrases` presets and copies it.
// Passphrases draw from the EFF large wordlist (CC BY 3.0 US, by the
// Electronic Frontier Foundation).
//
// The dropdown's paper plane lists your Bitwarden Sends, and creates a text
// Send that is deleted after an hour, a day, a week or 31 days.
type BitwardenConfig struct {
	// Server the login form logs in to. A logged-in account keeps the
	// server it logged in to.
	Server BitwardenServer `cfg:"server"`
	// Email the login form starts with.
	Email string `cfg:"email"`
	// Lock the vault when the session locks.
	LockWithSession bool `cfg:"lock-with-session"`
	// Unlock the vault with the password that unlocks the lock screen.
	// Useful only when the master password is the login password.
	UnlockWithSession bool `cfg:"unlock-with-session"`
	// Clear a copied secret from the clipboard after this many seconds,
	// unless something else was copied since. 0 leaves it there.
	ClipboardClearSeconds uint32 `cfg:"clipboard-clear-seconds,deprecated=clipboard-clear"`
	// Vault folder whose logins answer for Wi-Fi, 802.1X and VPN passwords
	// while the vault is open. A login is named exactly like its connection,
	// and does not ask for the master password again. Empty turns this off.
	NetworkFolder string `cfg:"network-folder"`
	// Vault folder for the keys that sandboxed apps' saved passwords are
	// encrypted with, so they survive a reinstall and are the same on every
	// computer. Each app asks you first. Empty keeps the keys in the keyring
	// only.
	PortalFolder string `cfg:"portal-folder"`
	// Password presets the dropdown's generator offers. Generating
	// copies a new password as a secret, cleared after
	// `clipboard-clear-seconds`.
	GeneratorPasswords []BitwardenPasswordPreset `cfg:"generator-passwords"`
	// Passphrase presets the dropdown's generator offers, of words from
	// the EFF large wordlist. Generating copies a new passphrase as a
	// secret, cleared after `clipboard-clear-seconds`.
	GeneratorPassphrases []BitwardenPassphrasePreset `cfg:"generator-passphrases"`
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ count }}"` - "142"
	Format string `cfg:"format"`
	// Icon while the vault is locked or logged out.
	IconLocked string `cfg:"icon-locked"`
	// Icon while the vault is open.
	IconUnlocked string `cfg:"icon-unlocked"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// Display label.
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click. Defaults to opening the vault dropdown.
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
}

// DefaultsBitwarden returns the schema defaults.
func DefaultsBitwarden() BitwardenConfig {
	password, passphrase := DefaultsBitwardenPasswordPreset(), DefaultsBitwardenPassphrasePreset()
	password.Name, passphrase.Name = "Password", "Passphrase"
	return BitwardenConfig{
		Server:                mustBitwardenServer(vaultserver.CloudUS),
		Email:                 "",
		LockWithSession:       true,
		UnlockWithSession:     false,
		ClipboardClearSeconds: 30,
		NetworkFolder:         "",
		PortalFolder:          "",
		GeneratorPasswords:    []BitwardenPasswordPreset{password},
		GeneratorPassphrases:  []BitwardenPassphrasePreset{passphrase},
		Format:                "{{ count }}",
		IconLocked:            symbolic.Lock,
		IconUnlocked:          symbolic.LockOpen,
		BorderShow:            false,
		BorderColor:           TokenBlue.Color(),
		IconShow:              true,
		Tooltip:               true,
		IconColor:             ColorValue{Kind: ColorAuto},
		IconBgColor:           TokenBlue.Color(),
		LabelShow:             false,
		LabelColor:            TokenFgDefault.Color(),
		LabelMaxLength:        0,
		ButtonBgColor:         TokenBgSurfaceElevated.Color(),
		LeftClick:             OpenDropdown(DropdownBitwarden),
		RightClick:            ClickAction{},
		MiddleClick:           ClickAction{},
		ScrollUp:              ClickAction{},
		ScrollDown:            ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c BitwardenConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}
