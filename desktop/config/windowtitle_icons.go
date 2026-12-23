package config

import "github.com/stubbedev/lys/desktop/resources/symbolic"

// WindowTitleBuiltinIcons are the window-title module's built-in icon
// mappings, in order: the first pattern
// matching the window class wins, after the user's icon-mappings.
var WindowTitleBuiltinIcons = []IconMapping{
	{"*brave*", symbolic.LogoBrave},
	{"*chromium*", symbolic.LogoGooglechrome},
	{"*firefox*", symbolic.LogoFirefox},
	{"*floorp*", symbolic.LogoFloorp},
	{"*google-chrome*", symbolic.LogoGooglechrome},
	{"*librewolf*", symbolic.LogoLibrewolf},
	{"*microsoft-edge*", symbolic.Globe},
	{"*opera*", symbolic.LogoOpera},
	{"*thorium*", symbolic.LogoGooglechrome},
	{"*tor*", symbolic.LogoTorbrowser},
	{"*vivaldi*", symbolic.LogoVivaldi},
	{"*waterfox*", symbolic.LogoFirefox},
	{"*zen*", symbolic.LogoZenbrowser},
	{"*helium*", symbolic.LogoHeliumbrowser},
	{"*alacritty*", symbolic.LogoAlacritty},
	{"*foot*", symbolic.Terminal},
	{"*ghostty*", symbolic.LogoGhostty},
	{"*gnome-terminal*", symbolic.Terminal},
	{"*kitty*", symbolic.Terminal},
	{"*konsole*", symbolic.Terminal},
	{"*wezterm*", symbolic.LogoWezterm},
	{"*xterm*", symbolic.Terminal},
	{"*code*", symbolic.Code},
	{"*emacs*", symbolic.LogoGnuemacs},
	{"*jetbrains*", symbolic.LogoJetbrains},
	{"*neovide*", symbolic.LogoNeovim},
	{"*sublime*", symbolic.LogoSublimetext},
	{"*vim*", symbolic.LogoVim},
	{"*zed*", symbolic.LogoZedindustries},
	{"*discord*", symbolic.LogoDiscord},
	{"*legcord*", symbolic.LogoDiscord},
	{"*vesktop*", symbolic.LogoDiscord},
	{"equibop", symbolic.LogoDiscord},
	{"*webcord*", symbolic.LogoDiscord},
	{"*element*", symbolic.LogoElement},
	{"*signal*", symbolic.LogoSignal},
	{"*slack*", symbolic.LogoSlack},
	{"*telegram*", symbolic.LogoTelegram},
	{"*thunderbird*", symbolic.LogoThunderbird},
	{"*dolphin*", symbolic.Folder},
	{"*nautilus*", symbolic.Folder},
	{"*nemo*", symbolic.Folder},
	{"*pcmanfm*", symbolic.Folder},
	{"*thunar*", symbolic.Folder},
	{"*mpv*", symbolic.LogoMpv},
	{"*spotify*", symbolic.LogoSpotify},
	{"*vlc*", symbolic.LogoVlcmediaplayer},
	{"*blender*", symbolic.LogoBlender},
	{"*gimp*", symbolic.LogoGimp},
	{"*inkscape*", symbolic.LogoInkscape},
	{"*krita*", symbolic.LogoKrita},
	{"libreoffice-base", symbolic.LogoLibreofficebase},
	{"libreoffice-calc", symbolic.LogoLibreofficecalc},
	{"libreoffice-draw", symbolic.LogoLibreofficedraw},
	{"libreoffice-math", symbolic.LogoLibreofficemath},
	{"libreoffice-writer", symbolic.LogoLibreofficewriter},
	{"libreoffice-impress", symbolic.LogoLibreofficeimpress},
	{"libreoffice*", symbolic.LogoLibreoffice},
	{"*obsidian*", symbolic.LogoObsidian},
	{"*steam*", symbolic.LogoSteam},
	{"*lutris*", symbolic.LogoLutris},
	{"*qbittorrent*", symbolic.LogoQbittorrent},
}

// IconMappingsSorted is icon-mappings in pattern order, the order the
// lookup walks.
func (c WindowTitleConfig) IconMappingsSorted() []IconMapping {
	return sortedIconMappings(c.IconMappings)
}
