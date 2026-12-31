agents-title = Agenten
agents-sessions = Projekte und Sitzungen
agents-untitled = Neue Sitzung
agents-works = Arbeitet
agents-waits = Wartet auf Sie
agents-failed = Fehlgeschlagen
agents-finished = Fertig
agents-new = Neue Sitzung
agents-new-in = Neue Sitzung in { $project }
agents-open-project = Projekt öffnen …
agents-choose-project = Ordner eines Projekts wählen
agents-search = Sitzungen durchsuchen
agents-first = Erste Sitzung beginnen
agents-more = Mehr anzeigen
agents-nothing-found = Nichts gefunden
agents-nothing-found-detail = Keine Sitzung hat diese Wörter im Titel.
agents-no-project-open = Projekt öffnen
agents-no-project-open-detail = Ein Projekt ist ein Ordner, in dem Agenten arbeiten. Seine Sitzungen stehen hier.
agents-none-open = Keine Sitzung ist geöffnet
agents-none-open-detail = Wählen Sie eine aus oder beginnen Sie mit { $key } eine neue.
agents-lost = Der Dienst der Agenten antwortet nicht. Es wird erneut versucht.
agents-read-failed = Die Sitzungen ließen sich nicht lesen
agents-find-failed = Diese Sitzung gibt es nicht
agents-begin-failed = Die Sitzung ließ sich nicht beginnen
agents-no-project = Das ist kein Ordner
agents-open-failed = Das Projekt ließ sich nicht öffnen
agents-try-again = Erneut versuchen
agents-undo = Rückgängig
agents-cancel = Abbrechen
agents-close = Schließen
agents-open = Öffnen
agents-shortcuts = Tastenkürzel
agents-keys-sessions = Sitzungen
agents-keys-window = Fenster
agents-next-session = Nächste Sitzung
agents-previous-session = Vorherige Sitzung
agents-sidebar-toggle = Seitenleiste ein- oder ausblenden
agents-sidebar-show = Seitenleiste einblenden
agents-sidebar-hide = Seitenleiste ausblenden
agents-sidebar-close = Seitenleiste schließen
agents-sidebar-width = Breite der Seitenleiste
agents-next-pane = Nächster Bereich
agents-copy-code = Code kopieren
agents-copy-failed = Das konnte nicht kopiert werden
agents-earlier = Früheres anzeigen
agents-earlier-failed = Früheres konnte nicht gelesen werden
agents-thinking = Denkt nach …
agents-thought = Nachgedacht
agents-thought-for = { $time } nachgedacht
agents-retrying = Das Modell hat nicht geantwortet ({ $why }). Es wird erneut versucht.
agents-folding = Fasst den Anfang der Sitzung zusammen, damit Platz bleibt
agents-stopped = Angehalten
agents-stopped-length = Die Antwort ist hier abgeschnitten: Sie war so lang, wie eine sein darf.
agents-stopped-declined = Das Modell wollte darauf nicht weiter antworten.
agents-stopped-interrupted = Hier unterbrochen, weil der Dienst beendet wurde.
agents-peer-said = Von der Sitzung „{ $session }“
agents-picture = Bild
agents-file = Datei { $name }
agents-call-runs = läuft
agents-call-never = nicht ausgeführt
agents-call-denied = abgelehnt
agents-call-cancelled = angehalten
agents-call-unknown = Ausgang unbekannt
agents-call-exit = Endstatus { $status }
agents-call-empty = Hierzu gibt es nichts weiter.
agents-ran-by-user = von Ihnen ausgeführt
agents-hook-refused = Der Hook { $hook } hat es abgelehnt: { $text }
agents-hook-halted = Der Hook { $hook } hat die Arbeit beendet: { $text }
agents-hook-told = Der Hook { $hook } sagt: { $text }
agents-hook-failed = Der Hook { $hook } ist fehlgeschlagen: { $text }
agents-conversation = Unterhaltung
agents-rename = Umbenennen
agents-renamed = Umbenannt in „{ $session }“
agents-delete = Löschen
agents-deleted = „{ $session }“ gelöscht
agents-redo = Wiederholen
agents-undo-failed = Das konnte nicht rückgängig gemacht werden
agents-change-failed = Das konnte nicht geändert werden
agents-keys-write = Schreiben
agents-field = Nachricht
agents-send = Senden
agents-new-line = Neue Zeile
agents-stop = Anhalten
agents-stop-failed = Es konnte nicht angehalten werden
agents-send-failed = Das wurde nicht gesendet: { $why }
agents-no-model = Es ist kein Modell eingerichtet. Fügen Sie in den Einstellungen einen KI-Anbieter hinzu.
agents-model = Modell
agents-queued = Wartet, bis das Modell dazu kommt
agents-queued-still = Wurde nicht gesendet, bevor der Dienst endete
agents-queued-from = Von „{ $session }“: { $text }
agents-go-on = Fortfahren
agents-take-back = Zurücknehmen
agents-take-back-failed = Das konnte nicht zurückgenommen werden
agents-add-files = Dateien hinzufügen
agents-remove-file = { $name } entfernen
agents-too-many-files = Mit einer Nachricht gehen höchstens { $count } Dateien.
agents-file-unread = Eine Datei konnte nicht gelesen werden.
agents-offered = Befehle und Dateien
agents-offers-failed = Was hier stehen kann, konnte nicht gelesen werden.
agents-to-ask = Zur offenen Frage
agents-more-asked = { $count ->
    [one] Danach wartet noch eine Frage
   *[other] Danach warten noch { $count } Fragen
}
agents-asked-by = Das fragt der Agent „{ $agent }“.
agents-asked-for = Das wollte die Sitzung „{ $session }“, nicht Sie.
agents-ask-run = Diesen Befehl ausführen?
agents-ask-folder = Im Ordner { $folder }
agents-ask-change = { $path } ändern?
agents-ask-do = Das erlauben?
agents-ask-questions = Einige Fragen
agents-ask-password = Ein Programm fragt nach einem Passwort
agents-ask-password-about = Ihre Eingabe wird nicht angezeigt und geht nur an dieses Programm. Der Agent sieht sie nie.
agents-ask-password-guessed = Das ist eine Vermutung. Wenn das Programm nach keinem Passwort fragt, kann der Agent hier selbst tippen.
agents-no-password = Kein Passwort
agents-exact = Was es genau tut
agents-diff-none = Der Text bleibt, wie er ist.
agents-diff-large = Die Änderung ist zu groß, um sie hier zu zeigen: { $added } Zeilen kommen hinzu und { $removed } fallen weg.
agents-once = Einmal erlauben
agents-always-project = Immer für dieses Projekt
agents-always-agent = Immer für diesen Agenten
agents-always-peer = Immer für diese Sitzung
agents-always-allows = „{ $button }“ erlaubt von nun an ohne Rückfrage:
agents-deny = Ablehnen
agents-answer-failed = Die Antwort kam nicht an
agents-answer = Antworten
agents-no-answer = Überspringen
agents-yes = Ja
agents-no = Nein
agents-open-page = { $host } öffnen
agents-allowed = Was immer erlaubt ist…
agents-allowed-in = Immer erlaubt in { $project }
agents-allowed-none = Noch nichts. Was Sie für dieses Projekt immer erlauben, steht hier.
agents-allowed-failed = Was immer erlaubt ist, konnte nicht gelesen werden
agents-ask-again = Wieder fragen
agents-effort = Aufwand
agents-effort-default = Standard
agents-effort-default-detail = Was das Modell von sich aus tut
agents-effort-none = Keiner
agents-effort-none-detail = Antwortet sofort, für die einfachsten Dinge
agents-effort-minimal = Minimal
agents-effort-minimal-detail = Schnell und günstig, für kleine Änderungen
agents-effort-low = Niedrig
agents-effort-low-detail = Zügig, für klare Aufgaben
agents-effort-medium = Mittel
agents-effort-medium-detail = Braucht etwas Zeit, gut für das meiste
agents-effort-high = Hoch
agents-effort-high-detail = Langsamer und teurer, für schwere Probleme
agents-effort-xhigh = Sehr hoch
agents-effort-xhigh-detail = Viel langsamer und teurer, für lange Arbeiten
agents-effort-max = Maximal
agents-effort-max-detail = Am langsamsten und teuersten, wenn sonst nichts hilft
agents-trash = Zuletzt gelöscht
agents-trash-detail = Gelöschte Sitzungen lassen sich { $days } Tage lang zurückholen. Danach sind sie endgültig weg.
agents-trash-when = { $project } · gelöscht: { $time }
agents-bring-back = Zurückholen
agents-brought-back = „{ $session }“ zurückgeholt
agents-spent = Kontext und Kosten
agents-context-full = Kontext zu { $percent } % voll
agents-dollars = { $amount } $
agents-dollars-under = unter { $amount } $
agents-tokens = { $count } Tokens
agents-tokens-of = { $count } von { $most } Tokens
agents-context = Kontext
agents-context-detail = Was das Modell bei jeder Nachricht liest. Wenn er fast voll ist, wird der Anfang der Sitzung zusammengefasst.
agents-cost = Bisherige Kosten
agents-cost-detail = Mit den Agenten, die diese Sitzung gestartet hat
agents-cost-unknown = unbekannt
agents-cost-unknown-detail = lys kennt nicht den Preis jedes Modells dieser Sitzung. Sie können ihn beim Anbieter in den Einstellungen eintragen.
agents-cost-flat = Keine Kosten nach Token
agents-cost-over = mehr als { $cost }
agents-read-new = Gelesen
agents-read-again = Erneut gelesen
agents-read-again-detail = Das Modell kannte es noch, das kostet weniger
agents-wrote = Geschrieben
agents-fold = Jetzt zusammenfassen
agents-fold-failed = Die Sitzung ließ sich nicht zusammenfassen
agents-review = Ansehen …
agents-review-project = Was das Projekt mitbringt …
agents-review-failed = Was das Projekt mitbringt, konnte nicht gelesen werden
agents-brings = Dieses Projekt bringt mit: { $what }. Nichts davon wird benutzt, bevor Sie dem Projekt vertrauen.
agents-brings-changed = Das hat sich geändert, seit Sie dem Projekt vertrauen: { $what }.
agents-brings-hooks = { $count ->
    [one] { $count } Hook
   *[other] { $count } Hooks
}
agents-brings-servers = { $count ->
    [one] { $count } MCP-Server
   *[other] { $count } MCP-Server
}
agents-brings-commands = { $count ->
    [one] { $count } Befehl
   *[other] { $count } Befehle
}
agents-brings-skills = { $count ->
    [one] { $count } Skill
   *[other] { $count } Skills
}
agents-brings-agents = { $count ->
    [one] { $count } Art von Agent
   *[other] { $count } Arten von Agenten
}
agents-brings-hook = Hook { $name }
agents-brings-server = MCP-Server { $name }
agents-brings-command = Befehl { $name }
agents-brings-skill = Skill { $name }
agents-brings-agent = Agent { $name }
agents-brings-nothing = Dieses Projekt bringt keine Hooks, MCP-Server oder Befehle mit.
agents-brings-problem = Das lässt sich nicht benutzen: { $why }
agents-brings-long = Das ist zu lang, um es hier zu zeigen. Öffnen Sie die Datei, um es zu lesen.
agents-trust-ask = { $project } vertrauen?
agents-trusted = Sie vertrauen { $project }
agents-trust-means = Wenn Sie ihm vertrauen, laufen seine Hooks und MCP-Server mit Ihren Rechten und ohne Rückfrage. Das Übrige wird Agenten gesagt. Ändert sich etwas davon, werden Sie wieder gefragt. Eine begonnene Sitzung bekommt keine neuen MCP-Server.
agents-trust = Diesem Projekt vertrauen
agents-trust-end = Nicht mehr vertrauen
agents-trust-not = Nicht vertrauen
agents-trusts = Sie vertrauen { $project }
agents-trusts-not = Sie vertrauen { $project } nicht mehr
agents-trust-stale = Das Projekt hat sich geändert, seit Sie es angesehen haben
agents-go-back = Zurückgehen …
agents-go-back-here = Vor diese Nachricht zurückgehen …
agents-only-files = Nur Dateien
agents-back-choose = Vor welche Nachricht zurückgehen?
agents-back-earlier = Für ältere Nachrichten drücken Sie zuerst „Früheres anzeigen“ über der Unterhaltung.
agents-back-failed = Die Sitzung konnte nicht zurückgehen
agents-back-busy = Die Sitzung oder eine andere in diesem Projekt arbeitet gerade
agents-back-both = Die Unterhaltung und die Dateien
agents-back-conversation = Nur die Unterhaltung
agents-back-files = Nur die Dateien
agents-back-ask = Vor „{ $text }“ zurückgehen?
agents-back-drops = Was ab da gesagt wurde, fällt weg, und Ihre Nachricht steht wieder im Feld.
agents-back-undo = Sie können das rückgängig machen.
agents-back-undone = Zurückgehen rückgängig machen
agents-back-do = Zurückgehen
agents-went-back = Vor „{ $text }“ zurückgegangen
agents-back-created = { $path } kommt zurück
agents-back-changed = { $path } wird zurückgeändert
agents-back-deleted = { $path } wird gelöscht
agents-back-by-other = { $change }, nicht von dieser Sitzung
agents-back-not-kept = Die Dateien wurden damals nicht aufgehoben, daher geht nur die Unterhaltung zurück.
agents-back-same = Die Dateien des Projekts sind, wie sie damals waren.
agents-back-count = { $count ->
    [one] { $count } Datei des Projekts ändert sich:
   *[other] { $count } Dateien des Projekts ändern sich:
}
agents-back-others = { $count ->
    [one] { $count } davon haben zuletzt Sie oder ein anderes Programm geschrieben, nicht diese Sitzung.
   *[other] { $count } davon haben zuletzt Sie oder ein anderes Programm geschrieben, nicht diese Sitzung.
}
agents-back-more = und { $count } weitere
agents-back-stays = Das lässt sich nicht zurücknehmen: was Befehle getan haben, Dateien außerhalb des Projekts und solche, die git ignoriert.
agents-back-left = { $count ->
    [one] { $count } Datei wurde inzwischen geschrieben und bleibt, wie sie ist: { $files }
   *[other] { $count } Dateien wurden inzwischen geschrieben und bleiben, wie sie sind: { $files }
}
agents-editor = Im eigenen Editor schreiben
agents-editor-none = Setzen Sie $VISUAL oder $EDITOR, um in einem Editor zu schreiben
agents-editor-failed = Der Text aus dem Editor konnte nicht übernommen werden
agents-find = In der Unterhaltung suchen
agents-find-nth = { $nth } von { $count }
agents-find-before = Früher
agents-find-after = Später
agents-more-actions = Weitere Aktionen
agents-add = Dateien, Befehle und mehr hinzufügen
agents-add-mention = Datei des Projekts nennen
agents-add-command = Befehl ausführen
agents-changes = Änderungen
agents-approvals = Wann gefragt wird
agents-approvals-rules = Erst fragen
agents-approvals-rules-detail = Fragt vor Befehlen und vor Änderungen, bei denen Ihre Regeln es verlangen
agents-approvals-all = Nie fragen
agents-approvals-all-detail = Führt alles ohne Rückfrage aus, außer was Ihre Regeln verbieten
agents-tokens-thousands = { $count } Tsd. Token
agents-did-run =
    { $count ->
        [one] einen Befehl ausgeführt
       *[other] { $count } Befehle ausgeführt
    }
agents-did-read =
    { $count ->
        [one] eine Datei gelesen
       *[other] { $count } Dateien gelesen
    }
agents-did-search =
    { $count ->
        [one] einmal gesucht
       *[other] { $count }-mal gesucht
    }
agents-did-edit =
    { $count ->
        [one] eine Datei bearbeitet
       *[other] { $count } Dateien bearbeitet
    }
agents-did-fetch =
    { $count ->
        [one] eine Seite geöffnet
       *[other] { $count } Seiten geöffnet
    }
agents-did-other =
    { $count ->
        [one] ein Schritt
       *[other] { $count } Schritte
    }
agents-field-new = Eine Änderung in { $project } oder eine Frage dazu
agents-field-goes-on = Antworten …
agents-new-ask = Was machen wir in { $project }?
agents-new-project = Projekt: { $project }
agents-recent = Zuletzt
agents-folded = { $count ->
    [one] { $count } Sitzung
   *[other] { $count } Sitzungen
}
agents-fold-project = Projekt ein- oder ausklappen
agents-copy = Kopieren
agents-copy-message = Nachricht kopieren
agents-open-picture = Bild öffnen
agents-open-picture-failed = Das Bild konnte nicht geöffnet werden
agents-always-what = Was erlaubt „{ $button }“?
agents-approvals-edits = Frei bearbeiten
agents-approvals-edits-detail = Fragt nie vor Änderungen an Dateien im Projekt, vor Befehlen weiterhin
agents-never-ask = In dieser Sitzung nie fragen?
agents-never-ask-means = Agenten in { $project } dürfen ohne Rückfrage jeden Befehl ausführen und jede Datei ändern, die Sie ändern können.
agents-never-ask-ends = Was Ihre Regeln verbieten, bleibt verboten. Das gilt nur für diese Sitzung.
agents-place = Wo gearbeitet wird
agents-place-project = In { $project }
agents-place-project-detail = Ändert Ihre Dateien direkt
agents-place-copy = In einer Kopie
agents-place-copy-detail = Ihre Dateien bleiben, wie sie sind, bis Sie die Änderungen übernehmen
agents-place-from = Womit die Kopie beginnt
agents-place-now = Wie es jetzt ist
agents-place-now-on = { $branch }, wie es jetzt ist
agents-place-now-detail = Mit dem, was noch nicht committet ist
agents-copy-on = Arbeitet in einer Kopie, auf { $branch }
agents-copy-bring = Änderungen übernehmen
agents-copy-open = Ordner öffnen
agents-copy-drop = Kopie verwerfen …
agents-copy-keep = Behalten
agents-copy-brought = { $count ->
    [one] { $count } Datei in { $project } übernommen
   *[other] { $count } Dateien in { $project } übernommen
}
agents-copy-nothing = { $project } hat schon alles
agents-copy-clashes = Es wurde nichts übernommen
agents-copy-clashes-means = Diese Dateien haben sich in der Kopie und in { $project } an denselben Stellen geändert. Lassen Sie sie in der Kopie zusammenführen, oder ändern Sie sie selbst:
agents-copy-bring-failed = Die Änderungen konnten nicht übernommen werden
agents-copy-busy = Die Sitzung arbeitet gerade
agents-copy-look-failed = Die Kopie konnte nicht gelesen werden
agents-copy-stale = Die Kopie hat sich geändert, seit Sie sie angesehen haben
agents-copy-drop-failed = Die Kopie konnte nicht verworfen werden
agents-copy-dropped = Die Kopie ist weg, und die Sitzung geht in { $project } weiter
agents-copy-drop-ask = Die Kopie verwerfen?
agents-copy-files = { $count ->
    [one] { $count } geänderte Datei gibt es nur in der Kopie:
   *[other] { $count } geänderte Dateien gibt es nur in der Kopie:
}
agents-copy-commits = { $count ->
    [one] { $count } Commit gibt es nur in der Kopie:
   *[other] { $count } Commits gibt es nur in der Kopie:
}
agents-copy-ignored = Auch Dateien, die Git ignoriert, gehen verloren:
agents-copy-drop-means = Das kann nicht rückgängig gemacht werden. Die Unterhaltung bleibt.
agents-copy-drop-do = Verwerfen
agents-clear = Leeren
agents-choose = Auswählen
agents-copied = Kopiert
agents-scroll = Blättern
agents-models-failed = Die Modelle konnten nicht geladen werden
agents-question-of = Frage { $nth } von { $count }
agents-goal = Ziel …
agents-goal-clear = Ziel entfernen
agents-goal-ask = Was soll diese Sitzung erreichen?
agents-goal-means = Der Agent arbeitet, bis das erreicht ist. Jedes Mal, wenn er fertig ist, prüft ein Modell das Ziel, bis zu { $count }-mal nach Ihrer letzten Nachricht, und sagt, was fehlt.
agents-goal-set = Ziel setzen
agents-goal-not-set = Das Ziel konnte nicht gesetzt werden
agents-goal-not-cleared = Das Ziel konnte nicht entfernt werden
agents-goal-line = Ziel: { $goal }
agents-goal-open = Noch nicht erreicht
agents-goal-met = Erreicht
agents-goal-asks = Angehalten: Sie werden gebraucht
agents-goal-cancelled = Von Ihnen angehalten
agents-goal-failed = Durch einen Fehler angehalten
agents-goal-spent = Angehalten: immer noch nicht erreicht
agents-goal-unjudged = Angehalten: Das Ziel konnte nicht geprüft werden
agents-goal-resumes = Mit Ihrer nächsten Nachricht geht es weiter.
agents-goal-rounds = { $count ->
    [one] einmal geprüft
   *[other] { $count }-mal geprüft
}
agents-judging = Prüft das Ziel
