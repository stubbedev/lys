### lysctl power

power-summary = Le profil d’énergie, la batterie, la consommation, la veille et l’alimentation des périphériques
power-service = le service d’énergie
power-off = désactivé
power-charge-summary = { $limit }, { $why }
power-charge-summary-full-by = { $limit }, { $why }, pleine à { $time }
power-health-capacity = { $percent }, { $full } sur { $design } { $unit }
power-health-cycles = { $count ->
    [one] { $count } cycle
   *[other] { $count } cycles
}
power-health-both = { $capacity }, { $cycles }
power-sleep-summary = { $asleep }, { $depth }
power-label-charge = Charge
power-label-next-unplug = Prochain débranchement
power-label-health = État de la batterie
power-label-energy = Énergie
power-label-paused = En pause
power-label-last-sleep = Dernière veille
power-label-limit = Limite
power-label-resumes-under = Reprend sous
power-label-full-by = Pleine à
power-label-dock = Station d’accueil
power-label-power = Puissance
power-label-cpu = CPU
power-label-gpu = GPU
power-label-wakeups = Réveils/s
power-label-impact = Impact
power-label-unit = Unité
power-label-scope = Portée
power-label-error = Erreur
power-label-slept = Endormi
power-label-for = Durée
power-label-depth = Profondeur
power-label-deepest = État le plus profond
power-label-drain = Consommation
power-label-woken-by = Réveillé par
power-label-kept-shallow-by = Maintenu léger par
power-label-hibernated = Hibernation
power-label-policy = Politique
power-label-left-to = Laissé à
power-label-setting = Réglage
power-label-value = Valeur
power-label-why = Raison
power-label-usb-policy = Politique USB
power-label-product = Produit
power-label-wakes-from = Réveille depuis
power-label-stands-for = Représente
power-error-without = il fonctionne sans { $part } sur cette machine
power-error-measure = mesurer pendant { $time }

## status
power-status = Afficher le profil, la batterie, la puissance consommée, ce qui est en pause et la dernière veille
power-status-help = Une partie dont lys-power se passe, comme sur une machine sans le matériel, est désactivée. Le prochain débranchement est celui que prédisent pour aujourd’hui les débranchements enregistrés à ce moment de la semaine.

## profile
power-profile = Afficher ou changer le profil d’énergie
power-profile-help = Sans PROFILE, le profil actif est affiché.
power-profile-profile = Le profil à adopter
power-profile-example-1 = passer au suivant, du plus économe au plus rapide

## limit
power-limit = Afficher ou définir la charge à laquelle la batterie s’arrête
power-limit-help = Sans PERCENT, la limite est affichée, avec la raison pour laquelle la batterie se retient ou charge à fond. Une limite de 100 ne retient rien.
power-limit-percent = La charge à laquelle s’arrêter, en pourcentage

## full
power-full = Charger à 100 % jusqu’au prochain débranchement

## energy
power-energy = Afficher l’énergie que consomme chaque application, la plus gourmande d’abord
power-energy-help = Sur batterie, lys-power mesure en permanence et répond aussitôt. Sinon, il commence à mesurer, et la réponse attend d’avoir couvert la durée demandée.
power-energy-for = La durée minimale de la mesure, jusqu’à { $longest }
power-energy-empty = Aucune application n’était active.
power-error-measure-time = { $time } n’est pas une durée de mesure, qui est d’au plus { $longest }

## paused
power-paused = Lister les unités d’arrière-plan choisies pour être mises en pause sur batterie, et celles qui le sont
power-paused-empty = Aucune unité n’est choisie pour être mise en pause.

## resume
power-resume = Reprendre les unités en pause jusqu’au prochain débranchement

## sleeps
power-sleeps = Afficher comment se sont passées les dernières veilles, la plus récente d’abord
power-sleeps-help = Chacune avec sa profondeur, ce qu’elle a tiré de la batterie, ce qui l’a maintenue légère et ce qui l’a réveillée.
power-sleeps-empty = Aucune veille n’a encore été mesurée.

## devices
power-devices = Afficher le réglage qui éteint chaque périphérique inactif, et pourquoi il est géré ou laissé tel quel
power-devices-help = Une valeur que lys-power doit encore appliquer est affichée avec celle vers laquelle elle passe. Tant qu’un autre gestionnaire d’énergie tourne, tous les réglages lui sont laissés.
power-devices-empty = Aucun périphérique n’a de réglage d’alimentation.

## wakers
power-wakers = Lister les périphériques qui peuvent réveiller la machine
power-wakers-help = Avec la politique USB battery, les périphériques USB amovibles perdent cette capacité sur batterie ; avec keep, chaque périphérique la garde.
power-wakers-empty = Aucun périphérique ne peut réveiller la machine.
