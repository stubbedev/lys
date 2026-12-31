# Launcher (rofi replacement)

settings-launcher-location = Position
    .description = Wo der Starter auf dem Bildschirm erscheint

settings-launcher-width = Breite
    .description = Wie breit der Starter ist, als Vielfaches seiner üblichen Breite oder in Pixeln

settings-launcher-lines = Zeilen
    .description = Sichtbare Ergebniszeilen

settings-launcher-monitor = Monitor
    .description = Der Bildschirm, auf dem der Starter erscheint

settings-launcher-modes = Modi
    .description = Aktivierte Modi in Tab-Reihenfolge (drun, run, window, ssh, filebrowser, combi, keys oder ein Skriptname)

settings-launcher-cycle = Auswahl umlaufen
    .description = Die Auswahl an den Listenenden umlaufen lassen

settings-launcher-matching = Abgleichmethode
    .description = Wie eingegebener Text mit Einträgen abgeglichen wird

settings-launcher-tokenize = In Wörter zerlegen
    .description = Jedes Wort der Suche unabhängig abgleichen

settings-launcher-negate-char = Negationszeichen
    .description = Ein nach diesem Zeichen getipptes Wort blendet die Treffer aus, die es enthalten

settings-launcher-normalize-match = Abgleich normalisieren
    .description = Akzente und Unicode-Varianten beim Abgleich ignorieren

settings-launcher-sort = Ergebnisse sortieren
    .description = Ergebnisse nach Trefferqualität statt Listenreihenfolge ordnen

settings-launcher-sorting-method = Sortiermethode
    .description = Ranking-Algorithmus bei aktivierter Sortierung

settings-launcher-case = Groß-/Kleinschreibung
    .description = Wie die Groß-/Kleinschreibung den Abgleich beeinflusst

settings-launcher-terminal = Terminal
    .description = Terminalemulator für Terminal-Apps; leer gelassen, wird ein installierter gesucht

settings-launcher-show-icons = Symbole anzeigen
    .description = Symbole neben den Einträgen anzeigen

settings-launcher-icon-theme = Symbolthema
    .description = Symbole der Zeilen im Starter; Standard folgt dem Symbolthema des Systems

settings-launcher-sidebar-mode = Seitenleistenmodus
    .description = Modus-Reiter am unteren Rand des Starters anzeigen

settings-launcher-auto-select = Automatisch auswählen
    .description = Automatisch übernehmen, wenn genau ein Ergebnis übrig ist

settings-launcher-hover-select = Auswahl beim Überfahren
    .description = Die Zeile unter dem Mauszeiger auswählen

settings-launcher-fixed-num-lines = Feste Höhe
    .description = Listenhöhe auf die eingestellte Zeilenzahl festlegen

settings-launcher-display-names = Anzeigenamen der Modi
    .description = Anzeigenamen pro Modus überschreiben (z. B. drun = "apps")

settings-launcher-scripts = Skriptmodi
    .description = Eigene Modi, jeder ein Name und das Programm, das seine Liste füllt

settings-launcher-keybindings = Tastenkürzel
    .description = Welche Tasten jede Aktion des Starters ausführen; eine unveränderte Aktion behält ihre üblichen Tasten

settings-launcher-mouse-bindings = Maustasten
    .description = Welche Maustasten und Scrollrichtungen jede Aktion des Starters auslösen, statt ihrer Standardbelegung

settings-launcher-font = Schrift
    .description = Schrift und Größe des Starters; Standard behält die Schrift der Shell

settings-launcher-styles = Stilvorlagen
    .description = Benannte Erscheinungsbilder, die ein Start beim Namen anfordern kann: jeder Name → das CSS, das während dieses Starts gilt

settings-launcher-preview-cmd = Vorschaubefehl
    .description = Befehl, der aus der Datei, dem zu schreibenden Bild und seiner Größe in Pixeln das Vorschaubild einer Zeile erzeugt; leer verwendet die Vorschaubildgeneratoren des Systems

settings-launcher-history = Verlauf
    .description = Startverlauf und Frecency-Ranking

settings-launcher-drun = Anwendungen
    .description = drun-Modus (Anwendungen)

settings-launcher-run = Befehle
    .description = run-Modus (Befehle)

settings-launcher-window = Fenster
    .description = Fensterwechsel-Modus

settings-launcher-ssh = SSH
    .description = SSH-Host-Modus

settings-launcher-filebrowser = Dateibrowser
    .description = Dateibrowser-Modus

settings-launcher-combi = Kombiniert
    .description = Modus mit kombinierten Modi

settings-launcher-history-enable = Verlauf aktivieren
    .description = Starts aufzeichnen und häufig genutzte Einträge zuerst einordnen

settings-launcher-history-max-size = Verlaufsgröße
    .description = Maximal gemerkte Einträge pro Modus

settings-launcher-drun-categories = Kategorien
    .description = Nur Anwendungen aus diesen Kategorien anzeigen; ist keine gewählt, erscheinen alle Anwendungen

settings-launcher-drun-exclude-categories = Ausgeschlossene Kategorien
    .description = Anwendungen aus diesen Kategorien ausblenden

settings-launcher-drun-match-fields = Abgleichfelder
    .description = Felder des Desktop-Eintrags, die beim Tippen durchsucht werden

settings-launcher-drun-display-format = Anzeigeformat
    .description = Was die Zeile jeder App zeigt; ein Teil in eckigen Klammern erscheint nur, wenn die App seinen Wert hat

settings-launcher-drun-show-actions = Aktionen anzeigen
    .description = Aktionen aus Desktop-Dateien als zusätzliche Zeilen anzeigen

settings-launcher-drun-url-launcher = URL-Starter
    .description = Befehl zum Öffnen von Einträgen, die Weblinks sind; Standard nutzt den eingebauten Öffner

settings-launcher-run-run-command = Ausführungsbefehl
    .description = Befehl, den ein bestätigter Eintrag ausführt, mit dem eingegebenen Befehl darin

settings-launcher-run-shell-command = Terminalbefehl
    .description = Befehl, der einen Eintrag in einem Terminal ausführt, aus dem Terminal und dem eingegebenen Befehl

settings-launcher-run-list-command = Listenbefehl
    .description = Zusätzlicher Befehl, dessen Ausgabezeilen Einträge hinzufügen

settings-launcher-window-format = Anzeigeformat
    .description = Was die Zeile jedes Fensters zeigt, aus Arbeitsfläche, App, Titel, Name und Rolle

settings-launcher-window-match-fields = Abgleichfelder
    .description = Fensterfelder, die beim Tippen durchsucht werden

settings-launcher-window-hide-active = Aktives Fenster ausblenden
    .description = Das aktuell fokussierte Fenster nicht in der Liste zeigen

settings-launcher-window-close-on-delete = Beim Löschen schließen
    .description = Umschalt+Entf schließt das ausgewählte Fenster

settings-launcher-ssh-client = SSH-Client
    .description = Programmdatei des SSH-Clients

settings-launcher-ssh-command = Verbindungsbefehl
    .description = Befehl, der sich mit einem Host verbindet, aus dem Terminal, dem SSH-Client und dem Host

settings-launcher-ssh-parse-hosts = /etc/hosts auswerten
    .description = Hosts aus /etc/hosts einbeziehen

settings-launcher-ssh-parse-known-hosts = known_hosts auswerten
    .description = Hosts aus ~/.ssh/known_hosts einbeziehen

settings-launcher-filebrowser-directory = Startordner
    .description = Ordner, in dem der Dateibrowser öffnet; leer gelassen, der persönliche Ordner

settings-launcher-filebrowser-sorting-method = Sortierung
    .description = Reihenfolge der Dateien

settings-launcher-filebrowser-directories-first = Ordner zuerst
    .description = Ordner vor Dateien auflisten

settings-launcher-filebrowser-show-hidden = Verborgene anzeigen
    .description = Verborgene Dateien anzeigen

settings-launcher-filebrowser-command = Öffnungsbefehl
    .description = Befehl zum Öffnen der gewählten Datei; Standard nutzt den eingebauten Öffner

settings-launcher-combi-modes = Kombinierte Modi
    .description = Modi, die in die kombinierte Liste einfließen

settings-launcher-combi-display-format = Anzeigeformat
    .description = Was jede Zeile zeigt, aus ihrem Modus und ihrem Text

settings-launcher-combi-files = Dateien finden
    .description = Dateien nach Namen in der kombinierten Liste, zuletzt verwendete zuerst

## LauncherLocation variants
enum-launcher-location-center = Mitte
enum-launcher-location-north-west = Oben links
enum-launcher-location-north = Oben
enum-launcher-location-north-east = Oben rechts
enum-launcher-location-east = Rechts
enum-launcher-location-south-east = Unten rechts
enum-launcher-location-south = Unten
enum-launcher-location-south-west = Unten links
enum-launcher-location-west = Links

## LauncherMatching variants
enum-launcher-matching-normal = Normal
enum-launcher-matching-regex = Regex
enum-launcher-matching-glob = Glob
enum-launcher-matching-fuzzy = Unscharf
enum-launcher-matching-prefix = Präfix

## LauncherSorting variants
enum-launcher-sorting-levenshtein = Levenshtein
enum-launcher-sorting-fzf = FZF

## LauncherCase variants
enum-launcher-case-insensitive = Ignorieren
enum-launcher-case-smart = Intelligent
enum-launcher-case-sensitive = Beachten

## LauncherDrunField variants
enum-launcher-drun-field-name = Name
enum-launcher-drun-field-generic = Allgemeiner Name
enum-launcher-drun-field-exec = Befehl
enum-launcher-drun-field-categories = Kategorien
enum-launcher-drun-field-comment = Kommentar
enum-launcher-drun-field-keywords = Schlüsselwörter

## LauncherWindowField variants
enum-launcher-window-field-title = Titel
enum-launcher-window-field-class = Klasse
enum-launcher-window-field-name = Name
enum-launcher-window-field-role = Rolle
enum-launcher-window-field-desktop = Arbeitsfläche

## LauncherFileSort variants
enum-launcher-file-sort-name = Name
enum-launcher-file-sort-mtime = Geändert
enum-launcher-file-sort-atime = Zugegriffen
enum-launcher-file-sort-ctime = Erstellt

## Animations
settings-animations-launcher = Starter
    .description = Ein-/Ausblendanimation des Anwendungsstarters überschreiben

# Search panel

settings-launcher-search = Suchfeld
    .description = Das Feld, das lysctl launcher -show search öffnet

settings-launcher-search-providers = Quellen
    .description = Was die Liste durchsucht

settings-launcher-search-web-engine = Name der Websuche
    .description = Name der Suchmaschine in der Ersatzzeile

settings-launcher-search-web-url = URL der Websuche
    .description = Die URL, mit {"{"}query{"}"} an der Stelle des Suchbegriffs

settings-launcher-search-fallbacks = Ausweichsuchen
    .description = Was die Liste beschließt, um anderswo zu suchen, in dieser Reihenfolge: alle, wenn nichts passt oder die Suche lang ist, sonst die erste

settings-launcher-search-file-roots = Ordner des Dateiindex
    .description = Ordner, die der Dateiindex durchläuft; leer indiziert den persönlichen Ordner

settings-launcher-search-file-exclude = Ausnahmen des Dateiindex
    .description = Ordnernamen, die der Dateiindex überspringt

settings-launcher-search-content-roots = Nach Inhalt durchsuchte Ordner
    .description = Ordner, deren Textdateien, Markdown, PDFs und Office-Dokumente nach ihrem Text gefunden werden; keiner wird gelesen, solange er nicht hinzugefügt ist

settings-launcher-search-commands-dir = Ordner für Skriptbefehle
    .description = Leer verwendet launcher/commands im Konfigurationsordner

settings-launcher-search-currency-rates = Wechselkurse
    .description = Die täglichen Referenzkurse der Europäischen Zentralbank höchstens einmal täglich für Währungsantworten abrufen

settings-launcher-search-previews = Vorschauen
    .description = Seitenbereich für Dateien, Textbausteine, Fenster und Einträge der Zwischenablage im Suchfeld sowie in den Fenster- und Zwischenablage-Modi anzeigen

settings-launcher-search-quicklinks = Schnelllinks
    .description = Links, die nach Name oder Schlüsselwort geöffnet werden

settings-launcher-search-snippets = Textbausteine
    .description = Text, der nach Name, Stichwort oder Ordner eingefügt oder kopiert wird, Platzhalter beim Einsetzen ausgefüllt
settings-launcher-search-aliases = Aliasse
settings-launcher-search-favourites = Favoriten
settings-launcher-search-hotkeys = Tastenkürzel
    .description = Zeilen, die eine Taste von überall ausführt, jede als lys-wm-Tastenbelegung aufgezeichnet





settings-launcher-search-spelling-languages = Rechtschreibwörterbücher
    .description = Die installierten Hunspell-Wörterbücher, gegen die spell prüft; leer nimmt die der Sitzungssprachen

settings-launcher-search-translate = Übersetzung
    .description = Der LibreTranslate-Server, den tr fragt, und nur bei Eingabe

settings-launcher-translate-url = Übersetzungsserver
    .description = https://-Adresse eines LibreTranslate-Servers, oder http:// für einen Server auf diesem Rechner; leer lässt die Übersetzung aus

settings-launcher-translate-api-key = Übersetzungs-API-Schlüssel
    .description = Der API-Schlüssel des Servers, oder ${"{"}NAME{"}"}, um ihn aus der Umgebung zu lesen; leer für einen Server, der keinen verlangt

enum-launcher-search-provider-apps = Anwendungen
enum-launcher-search-provider-windows = Offene Fenster
enum-launcher-search-provider-window-positions = Fensterpositionen
enum-launcher-search-provider-workspaces = Arbeitsbereiche
enum-launcher-search-provider-keybindings = Tastenkürzel
enum-launcher-search-provider-compositor = Compositor-Befehle
enum-launcher-search-provider-files = Dateien
enum-launcher-search-provider-file-contents = Dateiinhalte
enum-launcher-search-provider-screenshot-text = Text in Bildschirmfotos
enum-launcher-search-provider-contacts = Kontakte
enum-launcher-search-provider-mail = E-Mail
enum-launcher-search-provider-calculator = Rechner
enum-launcher-search-provider-system = Systembefehle
enum-launcher-search-provider-settings = Einstellungsseiten
enum-launcher-search-provider-clipboard = Verlauf der Zwischenablage
enum-launcher-search-provider-emoji = Emoji
enum-launcher-search-provider-characters = Unicode-Zeichen
enum-launcher-search-provider-vault = Bitwarden-Tresor
enum-launcher-search-provider-links = Schnelllinks und Textbausteine
enum-launcher-search-provider-browser-bookmarks = Browser-Lesezeichen
enum-launcher-search-provider-browser-history = Browserverlauf
enum-launcher-search-provider-quick-toggles = Schnellschalter
enum-launcher-search-provider-audio = Audio
enum-launcher-search-provider-keyboard-layouts = Tastaturbelegungen
enum-launcher-search-provider-caffeinate = Wach bleiben
enum-launcher-search-provider-brightness = Helligkeit
enum-launcher-search-provider-night-light = Nachtlicht
enum-launcher-search-provider-displays = Bildschirme
enum-launcher-search-provider-appearance = Erscheinungsbild
enum-launcher-search-provider-power = Energie
enum-launcher-search-provider-battery = Akku
enum-launcher-search-provider-wifi = WLAN-Netzwerke
enum-launcher-search-provider-vpn = VPN
enum-launcher-search-provider-bluetooth = Bluetooth-Geräte
enum-launcher-search-provider-ip-address = IP-Adresse
enum-launcher-search-provider-notifications = Benachrichtigungen
enum-launcher-search-provider-tray = Infobereich-Menüs
enum-launcher-search-provider-drives = Laufwerke
enum-launcher-search-provider-trash = Papierkorb
enum-launcher-search-provider-projects = Projekte
enum-launcher-search-provider-encoding = Kodieren und Dekodieren
enum-launcher-search-provider-hashes = Prüfsummen
enum-launcher-search-provider-generators = UUID- und Passwortgeneratoren
enum-launcher-search-provider-timestamps = Zeitstempel
enum-launcher-search-provider-colors = Farben
enum-launcher-search-provider-text-transforms = Textumwandlungen
enum-launcher-search-provider-spelling = Rechtschreibung
enum-launcher-search-provider-dictionary = Wörterbuch
enum-launcher-search-provider-translate = Übersetzung
enum-launcher-search-provider-selection = Aktionen für die Auswahl
enum-launcher-search-provider-timers = Timer und Erinnerungen
enum-launcher-search-provider-agents = Agenten
enum-launcher-search-provider-todos = Aufgaben
enum-launcher-search-provider-notes = Notizen
enum-launcher-search-provider-calculator-history = Rechnerverlauf
enum-launcher-search-provider-media = Mediensteuerung
enum-launcher-search-provider-capture = Bildschirmfotos und Aufnahme
enum-launcher-search-provider-calendar = Kalender
enum-launcher-search-provider-captures = Letzte Aufnahmen
enum-launcher-search-provider-user-services = Benutzerdienste
enum-launcher-search-provider-system-info = Systeminformationen
enum-launcher-search-provider-weather = Wetter
enum-launcher-search-provider-world-clock = Weltuhr
enum-launcher-search-provider-processes = Prozess beenden
enum-launcher-search-provider-scripts = Skriptbefehle
enum-launcher-search-provider-shell = Shell-Befehle
enum-launcher-search-provider-web = Websuche
enum-launcher-search-provider-passwords = Passwörter
enum-launcher-search-provider-verification-codes = Bestätigungscodes
enum-launcher-search-provider-password-generator = Passwortgenerator
enum-launcher-search-provider-bitwarden-send = Bitwarden Send
enum-launcher-search-provider-browser-tabs = Browser-Tabs
enum-launcher-fallback-web = Websuche
enum-launcher-fallback-quicklinks = Schnelllinks
enum-launcher-fallback-files = Dateien
enum-launcher-fallback-mail = E-Mail
enum-launcher-fallback-scripts = Skriptbefehle

## Format placeholders

settings-launcher-drun-display-format-placeholder-name = Name der Anwendung

settings-launcher-drun-display-format-placeholder-generic = Allgemeiner Name (z. B. Webbrowser)

settings-launcher-drun-display-format-placeholder-exec = Befehl, den der Eintrag ausführt

settings-launcher-drun-display-format-placeholder-categories = Kategorien des Desktop-Eintrags

settings-launcher-drun-display-format-placeholder-comment = Kommentar des Desktop-Eintrags

settings-launcher-window-format-placeholder-w = Arbeitsfläche

settings-launcher-window-format-placeholder-c = Fensterklasse

settings-launcher-window-format-placeholder-t = Fenstertitel

settings-launcher-window-format-placeholder-n = Fenstername (seine Klasse)

settings-launcher-window-format-placeholder-r = Fensterrolle (immer leer)

settings-launcher-combi-display-format-placeholder-mode = Modus, aus dem die Zeile stammt

settings-launcher-combi-display-format-placeholder-text = Der eigene Text der Zeile

# Emoji

settings-launcher-emoji = Emoji
    .description = Emoji im Suchfeld, im Emoji-Raster und im Emoji-Modus

settings-launcher-emoji-skin-tone = Hautfarbe
    .description = Die Hautfarbe von Personen- und Hand-Emoji; die Auswahl in den Aktionen eines Emoji macht sie zum Standard

## LauncherSkinTone variants
enum-launcher-skin-tone-none = Standard (Gelb)
enum-launcher-skin-tone-light = Hell
enum-launcher-skin-tone-medium-light = Mittelhell
enum-launcher-skin-tone-medium = Mittel
enum-launcher-skin-tone-medium-dark = Mitteldunkel
enum-launcher-skin-tone-dark = Dunkel

settings-launcher-run-run-command-placeholder-cmd = Der eingegebene Befehl
settings-launcher-run-shell-command-placeholder-terminal = Das Terminal
settings-launcher-run-shell-command-placeholder-cmd = Der eingegebene Befehl
settings-launcher-ssh-command-placeholder-terminal = Das Terminal
settings-launcher-ssh-command-placeholder-ssh-client = Der SSH-Client
settings-launcher-ssh-command-placeholder-host = Der Host
settings-launcher-preview-cmd-placeholder-input = Die Datei für die Vorschau
settings-launcher-preview-cmd-placeholder-output = Wohin das Vorschaubild geschrieben wird
settings-launcher-preview-cmd-placeholder-size = Die Größe des Vorschaubilds in Pixeln

## Quick links and snippets

settings-launcher-quicklink-name = Name
settings-launcher-quicklink-url = Adresse
settings-launcher-quicklink-keyword = Stichwort
settings-launcher-quicklink-icon = Symbol
settings-launcher-quicklink-url-placeholder-query = Die nach dem Stichwort getippten Wörter
settings-launcher-snippet-name = Name
settings-launcher-snippet-text = Text
settings-launcher-snippet-keyword = Stichwort
settings-launcher-snippet-folder = Ordner
settings-launcher-alias-alias = Alias
settings-launcher-alias-row = Zeile
settings-launcher-hotkey-row = Zeile
settings-launcher-hotkey-title = Titel

enum-launcher-search-provider-focused-app = Aktuelle App
enum-launcher-search-provider-clipboard-actions = Aktionen der Zwischenablage
enum-launcher-search-provider-focus = Fokus-Sitzungen
settings-launcher-focus-profile-name = Name
settings-launcher-focus-profile-block-apps = Gesperrte Apps
settings-launcher-focus-profile-allow-apps = Mitteilungen von
settings-launcher-focus-profile-allow-people = Nachrichten von

settings-launcher-search-focus-profiles = Fokus-Profile
    .description = Was eine Fokus-Sitzung sperrt und durchlässt, ein Profil je Art von Arbeit

enum-launcher-search-provider-ai = AI
enum-launcher-search-provider-ai-commands = AI Commands
enum-launcher-fallback-ai = Ask AI

# AI

settings-launcher-ai-command-name = Name
settings-launcher-ai-command-prompt = Prompt
settings-launcher-ai-command-keyword = Stichwort
settings-launcher-ai-model-id = Modell-ID
settings-launcher-ai-model-context-limit = Kontextgrenze
settings-launcher-ai-model-capabilities = Fähigkeiten
settings-launcher-ai-model-price = Preis
settings-launcher-ai-model-price-input = Eingabe
settings-launcher-ai-model-price-output = Ausgabe
settings-launcher-ai-model-price-cache-read = Aus dem Cache gelesen
settings-launcher-ai-model-price-cache-write = In den Cache geschrieben

enum-launcher-provider-type-anthropic = Anthropic
enum-launcher-provider-type-openai = OpenAI
enum-launcher-provider-type-gemini = Google Gemini
enum-launcher-provider-type-bedrock = Amazon Bedrock
enum-launcher-provider-type-azure = Azure OpenAI
enum-launcher-provider-type-vertex = Google Vertex AI
enum-launcher-provider-type-openai-compat = OpenAI-kompatibel
enum-launcher-provider-type-ollama = Ollama
enum-launcher-provider-type-lmstudio = LM Studio
enum-launcher-provider-type-llamacpp = llama.cpp
enum-launcher-provider-type-litellm = LiteLLM
enum-launcher-provider-type-omlx = oMLX
enum-launcher-backend-kind-command = Befehl
enum-launcher-backend-kind-socket = Socket
