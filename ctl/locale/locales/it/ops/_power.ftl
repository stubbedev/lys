### lysctl power

power-summary = Il profilo energetico, la batteria, i consumi, la sospensione e l’alimentazione dei dispositivi
power-service = il servizio energetico
power-off = disattivato
power-charge-summary = { $limit }, { $why }
power-charge-summary-full-by = { $limit }, { $why }, carica entro { $time }
power-health-capacity = { $percent }, { $full } di { $design } { $unit }
power-health-cycles = { $count ->
    [one] { $count } ciclo
   *[other] { $count } cicli
}
power-health-both = { $capacity }, { $cycles }
power-sleep-summary = { $asleep }, { $depth }
power-label-charge = Carica
power-label-next-unplug = Prossimo scollegamento
power-label-health = Salute della batteria
power-label-energy = Energia
power-label-paused = In pausa
power-label-last-sleep = Ultima sospensione
power-label-limit = Limite
power-label-resumes-under = Riprende sotto
power-label-full-by = Carica entro
power-label-dock = Dock
power-label-power = Potenza
power-label-cpu = CPU
power-label-gpu = GPU
power-label-wakeups = Risvegli/s
power-label-impact = Impatto
power-label-unit = Unità
power-label-scope = Ambito
power-label-error = Errore
power-label-slept = Sospeso
power-label-for = Durata
power-label-depth = Profondità
power-label-deepest = Stato più profondo
power-label-drain = Consumo
power-label-woken-by = Risvegliato da
power-label-kept-shallow-by = Tenuto leggero da
power-label-hibernated = Ibernato
power-label-policy = Criterio
power-label-left-to = Lasciato a
power-label-setting = Impostazione
power-label-value = Valore
power-label-why = Motivo
power-label-usb-policy = Criterio USB
power-label-product = Prodotto
power-label-wakes-from = Risveglia da
power-label-stands-for = Rappresenta
power-error-without = su questo computer funziona senza { $part }
power-error-measure = misura per { $time }

## status
power-status = Mostra il profilo, la batteria, la potenza assorbita, ciò che è in pausa e l’ultima sospensione
power-status-help = Una parte senza cui lys-power funziona, come su un computer privo di quell’hardware, risulta disattivata. Il prossimo scollegamento è quello che prevedono per oggi gli scollegamenti registrati in questo momento della settimana.

## profile
power-profile = Stampa o cambia il profilo energetico
power-profile-help = Senza PROFILE viene stampato quello attivo.
power-profile-profile = Il profilo a cui passare
power-profile-example-1 = passa al successivo, dal più parsimonioso al più veloce

## limit
power-limit = Stampa o imposta la carica a cui la batteria si ferma
power-limit-help = Senza PERCENT viene stampato il limite, con il motivo per cui la batteria si trattiene o si carica del tutto. Un limite di 100 non trattiene nulla.
power-limit-percent = La carica a cui fermarsi, in percentuale

## full
power-full = Carica al 100% fino al prossimo scollegamento

## energy
power-energy = Mostra l’energia che usa ogni app, la più affamata per prima
power-energy-help = A batteria lys-power misura di continuo e risponde subito. Altrimenti comincia a misurare, e la risposta attende di aver coperto il tempo richiesto.
power-energy-for = Il tempo minimo di misura, fino a { $longest }
power-energy-empty = Nessuna app era attiva.
power-error-measure-time = { $time } non è una durata di misura valida, che è al massimo { $longest }

## paused
power-paused = Elenca le unità in background scelte da mettere in pausa a batteria, e quali sono in pausa
power-paused-empty = Nessuna unità è scelta per la pausa.

## resume
power-resume = Riprendi le unità in pausa fino al prossimo scollegamento

## sleeps
power-sleeps = Mostra com’è andata l’ultima sospensione, dalla più recente
power-sleeps-help = Ognuna con quanto è stata profonda, quanto ha preso dalla batteria, cosa l’ha tenuta leggera e cosa l’ha risvegliata.
power-sleeps-empty = Non è ancora stata misurata nessuna sospensione.

## devices
power-devices = Mostra l’impostazione che spegne ogni dispositivo inattivo, e perché viene gestita o lasciata stare
power-devices-help = Un valore che lys-power deve ancora impostare è mostrato con quello verso cui sta passando. Finché è in esecuzione un altro gestore energetico, ogni impostazione è lasciata a lui.
power-devices-empty = Nessun dispositivo ha un’impostazione energetica.

## wakers
power-wakers = Elenca i dispositivi che possono risvegliare il computer
power-wakers-help = Con il criterio USB battery, i dispositivi USB rimovibili perdono questa capacità a batteria; con keep ogni dispositivo la mantiene.
power-wakers-empty = Nessun dispositivo può risvegliare il computer.
