settings-login-background-mode = Achtergrond
    .description = Hoe de achtergrond van het aanmeldscherm wordt getekend: effen kleur, een afbeelding of de bureaubladachtergrond

settings-login-background-image = Achtergrondafbeelding
    .description = Afbeelding achter het aanmeldscherm als de achtergrond Afbeelding is

settings-login-background-color = Achtergrondkleur
    .description = Vulkleur achter het aanmeldscherm als de achtergrond Kleur is

settings-login-blur = Vervaging
    .description = Hoe sterk een afbeeldings- of bureaubladachtergrond vervaagt; 0 houdt hem scherp

settings-login-show-clock = Klok tonen
    .description = Een klok boven de aanmeldvraag tonen

settings-login-clock-format = Klokformaat
    .description = Hoe de tijd op het aanmeldscherm eruitziet

settings-login-date-format = Datumformaat
    .description = Hoe de datum op het aanmeldscherm eruitziet

settings-login-max-attempts = Maximaal aantal pogingen
    .description = Verkeerde wachtwoorden op het vergrendelscherm voordat typen wordt geblokkeerd, terwijl het scherm vergrendeld blijft; 0 stelt geen grens

settings-login-show-failed-attempts = Mislukte pogingen tonen
    .description = Het aantal mislukte pogingen op het vergrendelscherm tonen

settings-login-lock-enabled = Ingeschakeld
    .description = lys-shell de sessie laten vergrendelen (reageert op loginctl lock-session en lysctl session lock)

settings-login-lock-external-confirms = Andere vergrendelaar bevestigt de vergrendeling
    .description = De vergrendelaar die in plaats hiervan wordt gebruikt meldt logind wanneer hij heeft vergrendeld, en de slaapstand wacht daarop, hoogstens vijf seconden. Laat dit uit als hij dat niet meldt, anders wacht elke slaapstand zo lang

settings-login-lock-lock-on-start = Vergrendelen bij start
    .description = De sessie vergrendelen zodra de shell start, voor opstellingen met automatisch aanmelden waarin het vergrendelscherm de toegangspoort is

settings-login-lock-grace-period-ms = Respijtperiode
    .description = Hoelang na het vergrendelen het scherm nog zonder wachtwoord ontgrendelt

settings-login-lock-blank-timeout-ms = Time-out voor zwart scherm
    .description = Het vergrendelscherm zwart maken na zo lang niets doen; wanneer de schermen uitgaan, stel je in op de pagina Inactiviteit en energie

settings-login-lock-pam-service = PAM-dienst
    .description = PAM-dienst die het wachtwoord controleert, zoals system-auth of login

settings-login-lock-show-media = Nu afspelend tonen
    .description = Het spelende nummer met afspelen/pauzeren en volgende op het vergrendelscherm tonen (alleen lokale hoesafbeeldingen)

settings-login-lock-show-battery = Accu tonen
    .description = De lading van de accu op het vergrendelscherm tonen; afwezig zonder accu

settings-login-lock-fingerprint = Vingerafdruk
    .description = Ontgrendelen met een geregistreerde vingerafdruk (fprintd) naast het wachtwoord

settings-login-lock-show-switch-user = Gebruiker wisselen tonen
    .description = "Gebruiker wisselen" aanbieden op het vergrendelscherm als de machine meer dan één account heeft
settings-login-lock-next-event = Volgende afspraak
    .description = Wat het vergrendelscherm zegt over de volgende afspraak op de dag zelf. Iedereen die langs uw scherm loopt kan het lezen; een privéafspraak toont nooit haar titel

settings-login-greeter-show-user-list = Gebruikerslijst tonen
    .description = Klikbare avatars van de aanmeldgebruikers van de machine boven het gebruikersnaamveld tonen

settings-login-greeter-show-power-buttons = Energieknoppen tonen
    .description = De knoppen uitschakelen/herstarten onderaan het aanmeldscherm tonen

settings-login-greeter-fingerprint = Aanmelden met vingerafdruk
    .description = Aanmelden met een geregistreerde vingerafdruk (fprintd) naast het wachtwoord

settings-login-greeter-match-cursor = Mijn cursor overnemen
    .description = De cursor van de laatst aangemelde sessie tonen in plaats van het thema en de grootte die hier zijn ingesteld

settings-login-greeter-cursor-theme = Cursorthema
    .description = Aanwijzerthema op het aanmeldscherm; niet ingesteld, dat van het systeem

settings-login-greeter-cursor-size = Cursorgrootte
    .description = Logische cursorgrootte; per beeldscherm geschaald zodat HiDPI-schermen een scherpe cursor krijgen

settings-login-greeter-screen-reader = Schermlezer
    .description = Schermlezer die het toegankelijkheidsmenu van het aanmeldscherm en Super+Alt+S starten; verborgen als hij niet is geïnstalleerd

enum-lock-event-nothing = Niets
enum-lock-event-time = Alleen de tijd
enum-lock-event-time-and-title = Tijd en titel
enum-lock-background-color = Kleur
enum-lock-background-image = Afbeelding
enum-lock-background-wallpaper = Achtergrond
