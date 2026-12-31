agents-title = Agenten
agents-sessions = Projecten en sessies
agents-untitled = Nieuwe sessie
agents-works = Aan het werk
agents-waits = Wacht op u
agents-failed = Mislukt
agents-finished = Klaar
agents-new = Nieuwe sessie
agents-new-in = Nieuwe sessie in { $project }
agents-open-project = Een project openen…
agents-choose-project = Kies de map van een project
agents-search = Sessies doorzoeken
agents-first = De eerste sessie beginnen
agents-more = Meer tonen
agents-nothing-found = Niets gevonden
agents-nothing-found-detail = Geen enkele sessie heeft deze woorden in de titel.
agents-no-project-open = Open een project
agents-no-project-open-detail = Een project is een map waarin agenten werken. De sessies ervan staan hier.
agents-none-open = Er is geen sessie geopend
agents-none-open-detail = Kies er een, of druk op { $key } om er een te beginnen.
agents-lost = De dienst van de agenten antwoordt niet. Er wordt opnieuw geprobeerd.
agents-read-failed = De sessies konden niet worden gelezen
agents-find-failed = Die sessie bestaat niet
agents-begin-failed = De sessie kon niet worden begonnen
agents-no-project = Dit is geen map
agents-open-failed = Het project kon niet worden geopend
agents-try-again = Opnieuw proberen
agents-undo = Ongedaan maken
agents-cancel = Annuleren
agents-close = Sluiten
agents-open = Openen
agents-shortcuts = Sneltoetsen
agents-keys-sessions = Sessies
agents-keys-window = Venster
agents-next-session = Volgende sessie
agents-previous-session = Vorige sessie
agents-sidebar-toggle = Zijbalk tonen of verbergen
agents-sidebar-show = Zijbalk tonen
agents-sidebar-hide = Zijbalk verbergen
agents-sidebar-close = Zijbalk sluiten
agents-sidebar-width = Breedte van de zijbalk
agents-next-pane = Volgend paneel
agents-copy-code = Code kopiëren
agents-copy-failed = Dit kon niet worden gekopieerd
agents-earlier = Eerdere tonen
agents-earlier-failed = Het eerdere kon niet worden gelezen
agents-thinking = Denkt na…
agents-thought = Nagedacht
agents-thought-for = { $time } nagedacht
agents-retrying = Het model gaf geen antwoord ({ $why }). Het wordt opnieuw geprobeerd.
agents-folding = Vat het begin van de sessie samen om ruimte te maken
agents-stopped = Gestopt
agents-stopped-length = Het antwoord is hier afgekapt: het was zo lang als toegestaan.
agents-stopped-declined = Het model wilde niet verdergaan.
agents-stopped-interrupted = Hier afgebroken omdat de dienst stopte.
agents-peer-said = Van de sessie ‘{ $session }’
agents-picture = Afbeelding
agents-file = Bestand { $name }
agents-call-runs = bezig
agents-call-never = niet uitgevoerd
agents-call-denied = geweigerd
agents-call-cancelled = gestopt
agents-call-unknown = uitkomst onbekend
agents-call-exit = eindstatus { $status }
agents-call-empty = Er is verder niets.
agents-ran-by-user = door u uitgevoerd
agents-hook-refused = De hook { $hook } weigerde het: { $text }
agents-hook-halted = De hook { $hook } beëindigde het werk: { $text }
agents-hook-told = De hook { $hook } zegt: { $text }
agents-hook-failed = De hook { $hook } is mislukt: { $text }
agents-conversation = Gesprek
agents-rename = Naam wijzigen
agents-renamed = Heet nu ‘{ $session }’
agents-delete = Verwijderen
agents-deleted = ‘{ $session }’ verwijderd
agents-redo = Opnieuw
agents-undo-failed = Dit kon niet ongedaan worden gemaakt
agents-change-failed = Dit kon niet worden gewijzigd
agents-keys-write = Schrijven
agents-field = Bericht
agents-send = Versturen
agents-new-line = Nieuwe regel
agents-stop = Stoppen
agents-stop-failed = Het kon niet worden gestopt
agents-send-failed = Dit is niet verstuurd: { $why }
agents-no-model = Er is geen model ingesteld. Voeg in de instellingen een AI-aanbieder toe.
agents-model = Model
agents-queued = Wacht tot het model eraan toekomt
agents-queued-still = Is niet verstuurd voordat de dienst stopte
agents-queued-from = Van ‘{ $session }’: { $text }
agents-go-on = Doorgaan
agents-take-back = Terugnemen
agents-take-back-failed = Dit kon niet worden teruggenomen
agents-add-files = Bestanden toevoegen
agents-remove-file = { $name } weghalen
agents-too-many-files = Met één bericht gaan hoogstens { $count } bestanden mee.
agents-file-unread = Een bestand kon niet worden gelezen.
agents-offered = Opdrachten en bestanden
agents-offers-failed = Wat hier kan staan, kon niet worden gelezen.
agents-to-ask = Naar wat er wordt gevraagd
agents-more-asked = { $count ->
    [one] Hierna wacht nog één vraag
   *[other] Hierna wachten nog { $count } vragen
}
agents-asked-by = De agent ‘{ $agent }’ vraagt dit.
agents-asked-for = De sessie ‘{ $session }’ wilde dit, niet u.
agents-ask-run = Deze opdracht uitvoeren?
agents-ask-folder = In de map { $folder }
agents-ask-change = { $path } wijzigen?
agents-ask-do = Dit toestaan?
agents-ask-questions = Een paar vragen
agents-ask-password = Een programma vraagt om een wachtwoord
agents-ask-password-about = Wat u typt is niet te zien en gaat alleen naar dit programma. De agent ziet het nooit.
agents-ask-password-guessed = Dit is een vermoeden. Als het programma niet om een wachtwoord vraagt, kan de agent hier zelf typen.
agents-no-password = Geen wachtwoord
agents-exact = Wat het precies doet
agents-diff-none = De tekst blijft zoals hij is.
agents-diff-large = De wijziging is te groot om hier te tonen: er komen { $added } regels bij en er gaan er { $removed } weg.
agents-once = Eenmaal toestaan
agents-always-project = Altijd voor dit project
agents-always-agent = Altijd voor deze agent
agents-always-peer = Altijd voor deze sessie
agents-always-allows = ‘{ $button }’ staat voortaan toe, zonder te vragen:
agents-deny = Weigeren
agents-answer-failed = Het antwoord kwam niet aan
agents-answer = Antwoorden
agents-no-answer = Overslaan
agents-yes = Ja
agents-no = Nee
agents-open-page = { $host } openen
agents-allowed = Wat altijd is toegestaan…
agents-allowed-in = Altijd toegestaan in { $project }
agents-allowed-none = Nog niets. Wat u voor dit project altijd toestaat, staat hier.
agents-allowed-failed = Wat altijd is toegestaan, kon niet worden gelezen
agents-ask-again = Weer vragen
agents-effort = Inspanning
agents-effort-default = Standaard
agents-effort-default-detail = Wat het model uit zichzelf doet
agents-effort-none = Geen
agents-effort-none-detail = Antwoordt meteen, voor de eenvoudigste dingen
agents-effort-minimal = Minimaal
agents-effort-minimal-detail = Snel en goedkoop, voor kleine wijzigingen
agents-effort-low = Laag
agents-effort-low-detail = Vlot, voor duidelijke taken
agents-effort-medium = Gemiddeld
agents-effort-medium-detail = Neemt wat tijd, goed voor het meeste werk
agents-effort-high = Hoog
agents-effort-high-detail = Trager en duurder, voor moeilijke problemen
agents-effort-xhigh = Zeer hoog
agents-effort-xhigh-detail = Veel trager en duurder, voor lang werk
agents-effort-max = Maximaal
agents-effort-max-detail = Het traagst en duurst, als niets anders volstaat
agents-trash = Onlangs verwijderd
agents-trash-detail = Verwijderde sessies zijn { $days } dagen lang terug te halen. Daarna zijn ze voorgoed weg.
agents-trash-when = { $project } · verwijderd: { $time }
agents-bring-back = Terughalen
agents-brought-back = ‘{ $session }’ teruggehaald
agents-spent = Context en kosten
agents-context-full = Context { $percent }% vol
agents-dollars = $ { $amount }
agents-dollars-under = minder dan $ { $amount }
agents-tokens = { $count } tokens
agents-tokens-of = { $count } van { $most } tokens
agents-context = Context
agents-context-detail = Wat het model bij elk bericht leest. Als die bijna vol is, wordt het begin van de sessie samengevat.
agents-cost = Kosten tot nu toe
agents-cost-detail = Met de agenten die deze sessie heeft gestart
agents-cost-unknown = Onbekend
agents-cost-unknown-detail = lys kent niet de prijs van elk model van deze sessie. U kunt die bij de provider opgeven in Instellingen.
agents-cost-flat = Geen kosten per token
agents-cost-over = meer dan { $cost }
agents-read-new = Gelezen
agents-read-again = Opnieuw gelezen
agents-read-again-detail = Het model kende het nog, dat kost minder
agents-wrote = Geschreven
agents-fold = Nu samenvatten
agents-fold-failed = De sessie kon niet worden samengevat
agents-review = Bekijken…
agents-review-project = Wat het project meebrengt…
agents-review-failed = Wat het project meebrengt, kon niet worden gelezen
agents-brings = Dit project brengt { $what } mee. Niets daarvan wordt gebruikt tot u het project vertrouwt.
agents-brings-changed = Dit is veranderd sinds u het project vertrouwt: { $what }.
agents-brings-hooks = { $count ->
    [one] { $count } hook
   *[other] { $count } hooks
}
agents-brings-servers = { $count ->
    [one] { $count } MCP-server
   *[other] { $count } MCP-servers
}
agents-brings-commands = { $count ->
    [one] { $count } opdracht
   *[other] { $count } opdrachten
}
agents-brings-skills = { $count ->
    [one] { $count } vaardigheid
   *[other] { $count } vaardigheden
}
agents-brings-agents = { $count ->
    [one] { $count } soort agent
   *[other] { $count } soorten agenten
}
agents-brings-hook = Hook { $name }
agents-brings-server = MCP-server { $name }
agents-brings-command = Opdracht { $name }
agents-brings-skill = Vaardigheid { $name }
agents-brings-agent = Agent { $name }
agents-brings-nothing = Dit project brengt geen hooks, MCP-servers of opdrachten mee.
agents-brings-problem = Dit is niet te gebruiken: { $why }
agents-brings-long = Dit is te lang om hier te tonen. Open het bestand om het te lezen.
agents-trust-ask = { $project } vertrouwen?
agents-trusted = U vertrouwt { $project }
agents-trust-means = Als u het vertrouwt, draaien de hooks en MCP-servers ervan met uw rechten, zonder te vragen. De rest is wat agenten te horen krijgen. Als er iets verandert, wordt het u opnieuw gevraagd. Een sessie die al begonnen is, krijgt geen nieuwe MCP-servers.
agents-trust = Dit project vertrouwen
agents-trust-end = Niet meer vertrouwen
agents-trust-not = Niet vertrouwen
agents-trusts = U vertrouwt { $project }
agents-trusts-not = U vertrouwt { $project } niet meer
agents-trust-stale = Het project is veranderd sinds u het bekeek
agents-go-back = Teruggaan…
agents-go-back-here = Teruggaan naar vóór dit bericht…
agents-only-files = Alleen bestanden
agents-back-choose = Naar vóór welk bericht teruggaan?
agents-back-earlier = Druk voor oudere berichten eerst op ‘Eerdere tonen’ boven het gesprek.
agents-back-failed = De sessie kon niet teruggaan
agents-back-busy = De sessie of een andere in dit project is aan het werk
agents-back-both = Het gesprek en de bestanden
agents-back-conversation = Alleen het gesprek
agents-back-files = Alleen de bestanden
agents-back-ask = Teruggaan naar vóór ‘{ $text }’?
agents-back-drops = Wat vanaf daar is gezegd, verdwijnt, en uw bericht staat weer in het veld.
agents-back-undo = U kunt dit ongedaan maken.
agents-back-undone = Teruggaan ongedaan maken
agents-back-do = Teruggaan
agents-went-back = Teruggegaan naar vóór ‘{ $text }’
agents-back-created = { $path } komt terug
agents-back-changed = { $path } wordt teruggezet
agents-back-deleted = { $path } wordt verwijderd
agents-back-by-other = { $change }, niet door deze sessie
agents-back-not-kept = De bestanden zijn toen niet bewaard, dus alleen het gesprek gaat terug.
agents-back-same = De bestanden van het project zijn zoals ze toen waren.
agents-back-count = { $count ->
    [one] { $count } bestand van het project verandert:
   *[other] { $count } bestanden van het project veranderen:
}
agents-back-others = { $count ->
    [one] { $count } daarvan is het laatst door u of een ander programma geschreven, niet door deze sessie.
   *[other] { $count } daarvan zijn het laatst door u of een ander programma geschreven, niet door deze sessie.
}
agents-back-more = en nog { $count }
agents-back-stays = Dit is niet terug te draaien: wat opdrachten hebben gedaan, bestanden buiten het project en bestanden die git negeert.
agents-back-left = { $count ->
    [one] { $count } bestand is intussen geschreven en blijft zoals het is: { $files }
   *[other] { $count } bestanden zijn intussen geschreven en blijven zoals ze zijn: { $files }
}
agents-editor = In uw editor schrijven
agents-editor-none = Stel $VISUAL of $EDITOR in om in een editor te schrijven
agents-editor-failed = De tekst uit uw editor kon niet worden overgenomen
agents-find = Zoeken in gesprek
agents-find-nth = { $nth } van { $count }
agents-find-before = Eerder
agents-find-after = Later
agents-more-actions = Meer acties
agents-add = Bestanden, opdrachten en meer toevoegen
agents-add-mention = Een bestand van het project noemen
agents-add-command = Een opdracht uitvoeren
agents-changes = Wijzigingen
agents-approvals = Wanneer er wordt gevraagd
agents-approvals-rules = Eerst vragen
agents-approvals-rules-detail = Vraagt vóór opdrachten, en vóór wijzigingen waarvoor uw regels dat vragen
agents-approvals-all = Nooit vragen
agents-approvals-all-detail = Voert alles uit zonder te vragen, behalve wat uw regels weigeren
agents-tokens-thousands = { $count } dzd. tokens
agents-did-run =
    { $count ->
        [one] één opdracht uitgevoerd
       *[other] { $count } opdrachten uitgevoerd
    }
agents-did-read =
    { $count ->
        [one] één bestand gelezen
       *[other] { $count } bestanden gelezen
    }
agents-did-search =
    { $count ->
        [one] één keer gezocht
       *[other] { $count } keer gezocht
    }
agents-did-edit =
    { $count ->
        [one] één bestand bewerkt
       *[other] { $count } bestanden bewerkt
    }
agents-did-fetch =
    { $count ->
        [one] één pagina geopend
       *[other] { $count } pagina’s geopend
    }
agents-did-other =
    { $count ->
        [one] één stap
       *[other] { $count } stappen
    }
agents-field-new = Vraag om een wijziging in { $project }, of stel een vraag
agents-field-goes-on = Antwoorden…
agents-new-ask = Wat gaan we doen in { $project }?
agents-new-project = Project: { $project }
agents-recent = Recent
agents-folded = { $count ->
    [one] { $count } sessie
   *[other] { $count } sessies
}
agents-fold-project = Project in- of uitklappen
agents-copy = Kopiëren
agents-copy-message = Bericht kopiëren
agents-open-picture = Afbeelding openen
agents-open-picture-failed = De afbeelding kon niet worden geopend
agents-always-what = Wat staat ‘{ $button }’ toe?
agents-approvals-edits = Vrij bewerken
agents-approvals-edits-detail = Vraagt nooit vóór wijzigingen in bestanden van het project, wel vóór opdrachten
agents-never-ask = Nooit vragen in deze sessie?
agents-never-ask-means = Agenten in { $project } mogen elke opdracht uitvoeren en elk bestand wijzigen dat u kunt wijzigen, zonder te vragen.
agents-never-ask-ends = Wat uw regels weigeren, blijft geweigerd. Dit geldt alleen voor deze sessie.
agents-place = Waar het werk gebeurt
agents-place-project = In { $project }
agents-place-project-detail = Wijzigt uw bestanden direct
agents-place-copy = In een kopie
agents-place-copy-detail = Uw bestanden blijven zoals ze zijn tot u de wijzigingen overneemt
agents-place-from = Waar de kopie mee begint
agents-place-now = Zoals het nu is
agents-place-now-on = { $branch }, zoals het nu is
agents-place-now-detail = Met wat u nog niet hebt gecommit
agents-copy-on = Werkt in een kopie, op { $branch }
agents-copy-bring = Wijzigingen overnemen
agents-copy-open = Map openen
agents-copy-drop = Kopie weggooien…
agents-copy-keep = Bewaren
agents-copy-brought = { $count ->
    [one] { $count } bestand overgenomen in { $project }
   *[other] { $count } bestanden overgenomen in { $project }
}
agents-copy-nothing = { $project } heeft alles al
agents-copy-clashes = Er is niets overgenomen
agents-copy-clashes-means = Deze bestanden zijn in de kopie en in { $project } op dezelfde plaatsen veranderd. Vraag om ze in de kopie samen te voegen, of wijzig ze zelf:
agents-copy-bring-failed = De wijzigingen konden niet worden overgenomen
agents-copy-busy = De sessie is aan het werk
agents-copy-look-failed = De kopie kon niet worden gelezen
agents-copy-stale = De kopie is veranderd sinds u die bekeek
agents-copy-drop-failed = De kopie kon niet worden weggegooid
agents-copy-dropped = De kopie is weg en de sessie gaat verder in { $project }
agents-copy-drop-ask = De kopie weggooien?
agents-copy-files = { $count ->
    [one] { $count } gewijzigd bestand staat alleen in de kopie:
   *[other] { $count } gewijzigde bestanden staan alleen in de kopie:
}
agents-copy-commits = { $count ->
    [one] { $count } commit staat alleen in de kopie:
   *[other] { $count } commits staan alleen in de kopie:
}
agents-copy-ignored = Bestanden die git negeert, verdwijnen ook:
agents-copy-drop-means = Dit kan niet ongedaan worden gemaakt. Het gesprek blijft.
agents-copy-drop-do = Weggooien
agents-clear = Wissen
agents-choose = Kiezen
agents-copied = Gekopieerd
agents-scroll = Schuiven
agents-models-failed = Kan de modellen niet laden
agents-question-of = Vraag { $nth } van { $count }
agents-goal = Doel…
agents-goal-clear = Doel wissen
agents-goal-ask = Wat moet deze sessie bereiken?
agents-goal-means = De agent werkt tot dit is bereikt. Telkens als hij klaar is, controleert een model het doel, tot { $count } keer na uw laatste bericht, en zegt wat er ontbreekt.
agents-goal-set = Doel instellen
agents-goal-not-set = Kan het doel niet instellen
agents-goal-not-cleared = Kan het doel niet wissen
agents-goal-line = Doel: { $goal }
agents-goal-open = Nog niet bereikt
agents-goal-met = Bereikt
agents-goal-asks = Gestopt: u bent nodig
agents-goal-cancelled = Door u gestopt
agents-goal-failed = Gestopt door een fout
agents-goal-spent = Gestopt: nog steeds niet bereikt
agents-goal-unjudged = Gestopt: het doel kon niet worden gecontroleerd
agents-goal-resumes = Met uw volgende bericht gaat het verder.
agents-goal-rounds = { $count ->
    [one] één keer gecontroleerd
   *[other] { $count } keer gecontroleerd
}
agents-judging = Controleert het doel
