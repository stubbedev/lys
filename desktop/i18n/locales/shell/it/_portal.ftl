### Portal Dialogs

portal-unnamed-app = Un’applicazione
portal-allow = Consenti
portal-allow-once = Consenti una volta
portal-allow-chat = Sempre per questa chat
portal-tool-title = Consentire { $tool }?
portal-permission = Autorizzazione
portal-deny = Nega
portal-cancel = Annulla

## Authentication
portal-auth-title = Autenticazione richiesta
portal-auth-submit = Autentica
portal-auth-detail = { $label }: { $value }

## Account information
portal-account-title = Condividere le informazioni dell’account?
portal-account-reason = Un’applicazione chiede il tuo nome e il tuo avatar.
portal-account-share = Condividi
portal-account-choose-picture = Scegli immagine…
portal-account-remove-picture = Rimuovi immagine

## Passwords
portal-password = Password
portal-password-repeat = Ripeti la password
portal-password-wrong = La password è errata. Riprova.
portal-password-empty = Inserisci una password.
portal-password-mismatch = Le password non corrispondono.
portal-password-unlock = Sblocca
portal-password-continue = Continua

## Wallpaper
portal-wallpaper-title = Impostare come sfondo?
portal-wallpaper-set = Imposta sfondo

## USB devices
portal-usb-title = Consentire l’accesso ai dispositivi USB?
portal-usb-body = L’app può usare i dispositivi che lasci selezionati finché non revochi l’accesso.
portal-usb-read-only = { $device }: sola lettura
portal-usb-read-write = { $device }: lettura e scrittura

## Launchers
portal-install-title = Installare «{ $name }»?
portal-install-title-unnamed = Installare l’avviatore?
portal-install-target = Apre { $address }
portal-install = Installa

## Applications
portal-open-title = Apri con
portal-open-target = Scegli un’applicazione per aprire «{ $target }».
portal-open-search = Cerca applicazioni…
portal-open-always = Usa sempre per questo tipo di file
portal-open = Apri

## Global shortcuts
portal-shortcuts-title = Scorciatoie globali
portal-shortcuts-allow = Consentire le scorciatoie globali?
portal-shortcuts-in-background = Funzionano mentre l’app è in background.
portal-shortcuts-unidentified = Non è stato possibile identificare questa app: durano solo finché non chiude questa sessione.
portal-shortcuts-none = Questa app non ha scorciatoie assegnate.
portal-shortcuts-config-keys = I tasti si impostano nelle scorciatoie del tuo compositor.
portal-shortcuts-config-bind = Da assegnare nel tuo compositor
portal-shortcuts-line = • { $shortcut }: { $keys }
portal-shortcuts-used-here = { $shortcut } usa già { $keys }
portal-shortcuts-used = Un’altra scorciatoia usa già { $keys }.
portal-shortcuts-refused = { $keys } non può essere una scorciatoia globale.
portal-shortcuts-unknown-key = { $keys } non è un tasto utilizzabile in una scorciatoia.
portal-shortcuts-save = Salva
portal-shortcuts-done = Fine
portal-shortcuts-close = Chiudi

## Remote control and input capture
portal-device-keyboard = la tua tastiera
portal-device-pointer = il tuo puntatore
portal-device-touchscreen = il tuo touchscreen
# { $items } are one or more phrases with commas between them, { $last } the last one
portal-phrases = { $items } e { $last }
portal-remote-title = Consentire il controllo remoto?
# { $asks } lists the next three
portal-remote-asks = Chiede di { $asks }.
portal-remote-control = controllare { $devices }
portal-remote-screen = vedere il tuo schermo
portal-remote-clipboard = usare i tuoi appunti
portal-remote-nothing = Chiede una sessione di desktop remoto senza dispositivi.
portal-capture-title = Consentire la cattura dell’input?
portal-capture-body = Chiede di prendere { $devices } quando il puntatore supera un bordo dello schermo, per controllare un altro computer. Super+Esc te ne ridà il controllo.

## Screenshot
portal-screenshot-title = Cattura una schermata
portal-screenshot-subtitle = Scegli che cosa catturare.
portal-screenshot-take = Cattura
portal-screenshot-grab = Cattura
portal-screenshot-screen = Schermo intero
portal-screenshot-window = Una finestra
portal-screenshot-area = Un’area
portal-screenshot-pointer = Mostra il puntatore

## Virtual display
portal-virtual-title = Aggiungere uno schermo virtuale?
portal-virtual-body = Vuole aggiungere uno schermo virtuale: la scrivania si estende su un nuovo schermo che solo lei mostra, e le finestre possono esservi spostate.
portal-virtual-add = Aggiungi schermo

## The app’s key in the vault
portal-secret-title = Conservare la chiave di questa app in Bitwarden?
portal-secret-body = La chiave cifra le password salvate da questa app. Nella tua cassaforte Bitwarden sopravvive a una reinstallazione ed è la stessa su ogni computer su cui usi la cassaforte. Una copia resta comunque nel portachiavi di questo computer.
portal-secret-keep = Nella cassaforte
portal-secret-local = Solo su questo computer

## Background
portal-background-title = { $app } è in esecuzione in background
portal-background-body = Non ha finestre aperte. Consentire di continuare l’esecuzione?
portal-background-forbid = Vieta

## Reminder of a shared screen
portal-reminder-title = { $app } può condividere il tuo schermo senza chiedere
portal-reminder-body = { $days ->
    [one] Lo hai consentito un giorno fa. Continuare a consentirlo?
   *[other] Lo hai consentito { $days } giorni fa. Continuare a consentirlo?
}
portal-reminder-keep = Mantieni
portal-reminder-revoke = Revoca
portal-reminder-settings = Apri impostazioni

## Inhibitors
portal-inhibit-reason = Richiesto dall’applicazione
