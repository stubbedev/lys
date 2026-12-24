### lysctl login

login-summary = Het inlogscherm, en wisselen naar een andere gebruiker
login-service-display-manager = de displaymanager
login-service-lock-screen = het vergrendelscherm
login-error-run = { $program } { $mode } uitvoeren

## switch-user
login-switch-user = De lopende sessies vergrendelen en het inlogscherm voor een andere gebruiker tonen
login-switch-user-help = Alleen root en gebruikers met een sessie die vanaf het inlogscherm gestart is, mogen dat.

## apply-config
login-apply-config = Het inlogscherm overzetten op de inloginstellingen van een bestand
login-apply-config-help = Het bestand bevat een login-tabel, of de sleutels ervan op het hoogste niveau. Het antwoord noemt het bestand waarin de wijziging geschreven is. Zonder een sessie die vanaf het inlogscherm gestart is, vraagt polkit om een beheerder. Waar greetd het inlogscherm draait, wijzigt root het met { $program } apply-config.
login-apply-config-file = Het YAML-bestand
login-apply-config-example-1 = tonen wat greeter.yaml instelt op het volgende inlogscherm

## record-cursor
login-record-cursor = Het volgende inlogscherm de cursor van deze sessie laten tonen
login-record-cursor-help = Leest XCURSOR_THEME, en XCURSOR_SIZE of HYPRCURSOR_SIZE. { $shell } doet dit bij het starten.
login-record-cursor-none = De sessie noemt geen cursor, dus er is niets vastgelegd

## check-pam
login-check-pam = Controleren of het vergrendelscherm je via een PAM-dienst kan ontgrendelen
login-check-pam-help = Er wordt om geen wachtwoord gevraagd en geen mislukte poging geteld. Dit mislukt met de reden als de dienst het niet kan.
login-check-pam-service = De PAM-dienst
login-check-pam-example-1 = de dienst controleren voordat login.lock.pam-service hem noemt
