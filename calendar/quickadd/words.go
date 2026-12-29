package quickadd

// words are what a language says days, times and places with. Alternatives are
// parted by a bar and the members of a list by a comma; letters are small and
// have no accents.
type words struct {
	// dayFirst is a language that writes 12/6 for the twelfth of June, and
	// dots one that writes 12.30 for a time.
	dayFirst, dots bool
	// halfBefore is a language whose half eight is 7:30, and afternoon one
	// that says five for 17:00.
	halfBefore, afternoon bool

	weekdays, weekdaysShort string
	months                  string
	numbers                 string

	today, tomorrow, dayAfter string
	// next is what the one after this is called, before or after its noun.
	next string
	// at is said before a time, on before a day, and from and to about a range
	// of either.
	at, on, from, to string
	// in is said before how long it is until then, forTime before how long it
	// lasts, and place before where it is.
	in, forTime, place string
	// of is said between a day and its month, and and between days.
	of, and string

	minutes, hours, days, weeks, monthsOf, years string

	every, workday, daily, weekly, monthly, yearly string

	half, clock, am, pm, noon, midnight   string
	morning, midday, evening, thisEvening string
	untilDay                              string
	allDay                                string
	// urgencies are high, medium and low.
	urgencies string
}

func languages(name string) (words, bool) {
	switch name {
	case "en":
		return words{
			afternoon:     true,
			weekdays:      "sunday|sundays,monday|mondays,tuesday|tuesdays,wednesday|wednesdays,thursday|thursdays,friday|fridays,saturday|saturdays",
			weekdaysShort: "sun,mon,tue|tues,wed,thu|thur|thurs,fri,sat",
			months:        "january|jan,february|feb,march|mar,april|apr,may,june|jun,july|jul,august|aug,september|sep|sept,october|oct,november|nov,december|dec",
			numbers:       "one|a|an,two,three,four,five,six,seven,eight,nine,ten,eleven,twelve",
			today:         "today", tomorrow: "tomorrow|tmr", dayAfter: "day after tomorrow|the day after tomorrow", next: "next",
			at: "at|at about|around", on: "on|on the|this|the", from: "from|between", to: "to|until|till|and|-|–", in: "in", forTime: "for", place: "at|in|@",
			of: "of", and: "and|,", minutes: "minute|minutes|min|mins", hours: "hour|hours|hr|hrs|h", days: "day|days", weeks: "week|weeks",
			monthsOf: "month|months", years: "year|years", every: "every|each", workday: "weekday|weekdays|workday|workdays",
			daily: "daily", weekly: "weekly", monthly: "monthly", yearly: "yearly|annually", half: "half|half past", clock: "o'clock|h",
			am: "am|a.m.", pm: "pm|p.m.", noon: "noon|midday", midnight: "midnight", morning: "morning|in the morning", midday: "afternoon|in the afternoon",
			evening: "evening|in the evening|night|at night", thisEvening: "tonight|this evening", untilDay: "until|till", allDay: "all day|all-day",
			urgencies: "!high|!urgent,!medium,!low",
		}, true
	case "de":
		return words{
			dayFirst: true, dots: true, halfBefore: true,
			weekdays:      "sonntag|sonntags,montag|montags,dienstag|dienstags,mittwoch|mittwochs,donnerstag|donnerstags,freitag|freitags,samstag|samstags|sonnabend",
			weekdaysShort: "so.,mo.,di.,mi.,do.,fr.,sa.",
			months:        "januar|jan|janner,februar|feb,marz|mar|maerz,april|apr,mai,juni|jun,juli|jul,august|aug,september|sep|sept,oktober|okt,november|nov,dezember|dez",
			numbers:       "ein|eine|einen|einer|einem|eins,zwei,drei,vier,funf,sechs,sieben,acht,neun,zehn,elf,zwolf",
			today:         "heute", tomorrow: "morgen", dayAfter: "ubermorgen", next: "nachste|nachster|nachsten|nachstes",
			at: "um|gegen|ab", on: "am|den|der|diesen|dem|an", from: "von|zwischen|vom", to: "bis|und|-|–|bis zum", in: "in", forTime: "fur", place: "in|im|bei|beim|@",
			of: "", and: "und|,", minutes: "minute|minuten|min", hours: "stunde|stunden|std|h", days: "tag|tage|tagen", weeks: "woche|wochen",
			monthsOf: "monat|monate|monaten", years: "jahr|jahre|jahren", every: "jeden|jede|jedes|alle", workday: "werktag|werktage",
			daily: "taglich", weekly: "wochentlich", monthly: "monatlich", yearly: "jahrlich", half: "halb", clock: "uhr|h",
			am: "vormittags|morgens", pm: "nachmittags|abends", noon: "mittag|mittags", midnight: "mitternacht", morning: "fruh|vormittag|morgen", midday: "nachmittag",
			evening: "abend|nacht", thisEvening: "heute abend|heute nacht", untilDay: "bis|bis zum", allDay: "ganztagig|den ganzen tag",
			urgencies: "!hoch|!dringend,!mittel,!niedrig",
		}, true
	case "es":
		return words{
			dayFirst: true, afternoon: true,
			weekdays:      "domingo|domingos,lunes,martes,miercoles,jueves,viernes,sabado|sabados",
			weekdaysShort: "dom,lun,mar,mie,jue,vie,sab",
			months:        "enero|ene,febrero|feb,marzo|mar,abril|abr,mayo|may,junio|jun,julio|jul,agosto|ago,septiembre|sep|sept|setiembre,octubre|oct,noviembre|nov,diciembre|dic",
			numbers:       "un|una|uno,dos,tres,cuatro,cinco,seis,siete,ocho,nueve,diez,once,doce",
			today:         "hoy", tomorrow: "manana", dayAfter: "pasado manana", next: "proximo|proxima|que viene",
			at: "a las|a la|a eso de las|sobre las", on: "el|este|el dia", from: "de|de las|desde las|desde|entre las|del", to: "a|a las|hasta|hasta las|y las|-|–|al",
			in: "en|dentro de", forTime: "durante|por", place: "en|@", of: "de|del", and: "y|,", minutes: "minuto|minutos|min", hours: "hora|horas|h", days: "dia|dias",
			weeks: "semana|semanas", monthsOf: "mes|meses", years: "ano|anos", every: "cada|todos los|todas las", workday: "dia laborable|dias laborables",
			daily: "diario|diariamente", weekly: "semanal|semanalmente", monthly: "mensual|mensualmente", yearly: "anual|anualmente", half: "", clock: "h|horas", //nolint:misspell // no English
			am: "de la manana|am|a.m.", pm: "de la tarde|de la noche|pm|p.m.", noon: "mediodia|al mediodia", midnight: "medianoche|a medianoche",
			morning: "por la manana", midday: "por la tarde", evening: "por la noche", thisEvening: "esta noche", untilDay: "hasta|hasta el", allDay: "todo el dia",
			urgencies: "!alta|!urgente,!media,!baja",
		}, true
	case "fr":
		return words{
			dayFirst:      true,
			weekdays:      "dimanche|dimanches,lundi|lundis,mardi|mardis,mercredi|mercredis,jeudi|jeudis,vendredi|vendredis,samedi|samedis",
			weekdaysShort: "dim,lun,mar,mer,jeu,ven,sam",
			months:        "janvier|janv,fevrier|fevr|fev,mars,avril|avr,mai,juin,juillet|juil,aout,septembre|sept,octobre|oct,novembre|nov,decembre|dec", //nolint:misspell // no English
			numbers:       "un|une,deux,trois,quatre,cinq,six,sept,huit,neuf,dix,onze,douze",
			today:         "aujourd'hui", tomorrow: "demain", dayAfter: "apres-demain|apres demain", next: "prochain|prochaine",
			at: "a|vers|des", on: "le|ce", from: "de|entre|du", to: "a|et|-|–|au|jusqu'a", in: "dans", forTime: "pendant", place: "a|au|chez|@",
			of: "", and: "et|,", minutes: "minute|minutes|min", hours: "heure|heures|h", days: "jour|jours", weeks: "semaine|semaines",
			monthsOf: "mois", years: "an|ans|annee|annees", every: "chaque|tous les|toutes les", workday: "jour ouvrable|jours ouvrables|jour ouvre|jours ouvres",
			daily: "quotidien|quotidiennement", weekly: "hebdomadaire", monthly: "mensuel|mensuellement", yearly: "annuel|annuellement", half: "", clock: "h|heures|heure",
			am: "du matin", pm: "du soir|de l'apres-midi", noon: "midi|a midi", midnight: "minuit|a minuit", morning: "matin|au matin", midday: "apres-midi|apres midi",
			evening: "soir|au soir", thisEvening: "ce soir", untilDay: "jusqu'au", allDay: "toute la journee",
			urgencies: "!haute|!urgent,!moyenne,!basse",
		}, true
	case "it":
		return words{
			dayFirst: true, dots: true,
			weekdays:      "domenica|domeniche,lunedi,martedi,mercoledi,giovedi,venerdi,sabato|sabati",
			weekdaysShort: "dom,lun,mar,mer,gio,ven,sab",
			months:        "gennaio|gen,febbraio|feb,marzo|mar,aprile|apr,maggio|mag,giugno|giu,luglio|lug,agosto|ago,settembre|set|sett,ottobre|ott,novembre|nov,dicembre|dic",
			numbers:       "un|una|uno,due,tre,quattro,cinque,sei,sette,otto,nove,dieci,undici,dodici",
			today:         "oggi", tomorrow: "domani", dayAfter: "dopodomani", next: "prossimo|prossima",
			at: "alle|all'|alle ore|ore|verso le", on: "il|questo|la|questa", from: "dalle|da|dal|tra le", to: "alle|a|e le|-|–|al|fino alle", in: "tra|fra", forTime: "per",
			place: "da|a|al|in|presso|@", of: "", and: "e|,", minutes: "minuto|minuti|min", hours: "ora|ore|h", days: "giorno|giorni", weeks: "settimana|settimane",
			monthsOf: "mese|mesi", years: "anno|anni", every: "ogni|tutti i|tutte le", workday: "giorno feriale|giorni feriali",
			daily: "quotidiano|quotidianamente", weekly: "settimanale|settimanalmente", monthly: "mensile|mensilmente", yearly: "annuale|annualmente", half: "", clock: "h",
			am: "di mattina|del mattino", pm: "di sera|del pomeriggio|di pomeriggio", noon: "mezzogiorno|a mezzogiorno", midnight: "mezzanotte|a mezzanotte",
			morning: "mattina|mattino", midday: "pomeriggio", evening: "sera|notte", thisEvening: "stasera|questa sera|stanotte", untilDay: "fino al|fino a", allDay: "tutto il giorno",
			urgencies: "!alta|!urgente,!media,!bassa",
		}, true
	case "nl":
		return words{
			dayFirst: true, dots: true, halfBefore: true,
			weekdays:      "zondag|zondags,maandag|maandags,dinsdag|dinsdags,woensdag|woensdags,donderdag|donderdags,vrijdag|vrijdags,zaterdag|zaterdags",
			weekdaysShort: "zo.,ma.,di.,wo.,do.,vr.,za.",
			months:        "januari|jan,februari|feb,maart|mrt,april|apr,mei,juni|jun,juli|jul,augustus|aug,september|sep|sept,oktober|okt,november|nov,december|dec",
			numbers:       "een,twee,drie,vier,vijf,zes,zeven,acht,negen,tien,elf,twaalf",
			today:         "vandaag", tomorrow: "morgen", dayAfter: "overmorgen", next: "volgende",
			at: "om|rond|vanaf", on: "op|deze|aanstaande", from: "van|tussen", to: "tot|en|-|–|tot en met|t/m", in: "over", forTime: "gedurende|voor", place: "bij|in|te|@",
			of: "", and: "en|,", minutes: "minuut|minuten|min", hours: "uur|uren|u", days: "dag|dagen", weeks: "week|weken",
			monthsOf: "maand|maanden", years: "jaar|jaren", every: "elke|iedere|elk|ieder|alle", workday: "werkdag|werkdagen",
			daily: "dagelijks", weekly: "wekelijks", monthly: "maandelijks", yearly: "jaarlijks", half: "half", clock: "uur|u",
			am: "'s ochtends|'s morgens", pm: "'s middags|'s avonds", noon: "12 uur 's middags", midnight: "middernacht", morning: "ochtend|vroeg", midday: "middag",
			evening: "avond|nacht", thisEvening: "vanavond|vannacht", untilDay: "tot|tot en met|t/m", allDay: "de hele dag|hele dag",
			urgencies: "!hoog|!dringend,!gemiddeld|!middel,!laag",
		}, true
	case "pt":
		return words{
			dayFirst:      true,
			weekdays:      "domingo|domingos,segunda-feira|segunda|segundas,terca-feira|terca|tercas,quarta-feira|quarta|quartas,quinta-feira|quinta|quintas,sexta-feira|sexta|sextas,sabado|sabados",
			weekdaysShort: "dom,seg,ter,qua,qui,sex,sab",
			months:        "janeiro|jan,fevereiro|fev,marco|mar,abril|abr,maio|mai,junho|jun,julho|jul,agosto|ago,setembro|set,outubro|out,novembro|nov,dezembro|dez",
			numbers:       "um|uma,dois|duas,tres,quatro,cinco,seis,sete,oito,nove,dez,onze,doze",
			today:         "hoje", tomorrow: "amanha", dayAfter: "depois de amanha", next: "proximo|proxima|que vem",
			at: "as|a|por volta das", on: "no|na|em|neste|nesta|no dia|dia", from: "das|de|entre as|do", to: "as|a|ate|ate as|e as|-|–|ao", in: "em|daqui a|dentro de", forTime: "durante|por",
			place: "em|no|na|@", of: "de", and: "e|,", minutes: "minuto|minutos|min", hours: "hora|horas|h", days: "dia|dias", weeks: "semana|semanas",
			monthsOf: "mes|meses", years: "ano|anos", every: "cada|todo|toda|todos os|todas as|toda a|todo o", workday: "dia util|dias uteis",
			daily: "diario|diariamente", weekly: "semanal|semanalmente", monthly: "mensal|mensalmente", yearly: "anual|anualmente", half: "", clock: "h|horas", //nolint:misspell // no English
			am: "da manha", pm: "da tarde|da noite", noon: "meio-dia|ao meio-dia", midnight: "meia-noite|a meia-noite", morning: "de manha", midday: "a tarde|de tarde",
			evening: "a noite|de noite", thisEvening: "hoje a noite|esta noite", untilDay: "ate|ate o dia|ate dia", allDay: "o dia todo|dia inteiro",
			urgencies: "!alta|!urgente,!media,!baixa",
		}, true
	}
	return words{}, false
}
