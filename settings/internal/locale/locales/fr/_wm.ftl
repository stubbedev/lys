### lys-settings: the lys-wm pages

settings-nav-wm-windows = Fenêtres
settings-page-wm-windows = Fenêtres
settings-nav-wm-effects = Ombre et flou
settings-page-wm-effects = Ombre et flou
settings-nav-wm-tiling = Pavage et onglets
settings-page-wm-tiling = Pavage et onglets
settings-nav-wm-binds = Raccourcis clavier
settings-page-wm-binds = Raccourcis clavier
settings-nav-wm-outputs = Écrans
settings-page-wm-outputs = Écrans
settings-nav-wm-session = Règles et session
settings-page-wm-session = Règles et session

wm-section-gaps = Espacement
    .description = L'espace autour et entre les fenêtres en mosaïque
wm-section-borders = Bordures
    .description = Le trait tracé autour de chaque fenêtre
wm-section-shape = Forme et transparence
    .description = L'arrondi des coins et l'opacité des fenêtres selon le focus
wm-section-shadow = Ombre
    .description = L'ombre sous les fenêtres
wm-section-blur = Flou
    .description = Ce qui transparaît derrière les fenêtres translucides
wm-section-overview = Vue d'ensemble
    .description = La vue de tous les espaces de travail à la fois
wm-section-drag = Aperçu du glissement
    .description = La fenêtre qui suit le pointeur pendant un glisser
wm-section-autotile = Pavage automatique
    .description = Où s'ouvre une nouvelle fenêtre en mosaïque
wm-section-tabs = Onglets
    .description = La barre au-dessus des groupes à onglets
wm-section-keyboard = Clavier
    .description = Disposition et répétition des touches
wm-section-pointer = Souris
    .description = Souris et trackballs
wm-section-touchpad = Pavé tactile
    .description = Toucher, défilement et vitesse
wm-section-trackpoint = Trackpoint
    .description = Pointeurs intégrés au clavier d'un portable
wm-section-binds = Touches et gestes
    .description = Les accords clavier et souris et les actions qu'ils lancent
wm-section-outputs = Sorties
    .description = Mode, échelle, position et couleur de chaque écran
wm-section-display = Affichage
    .description = Les réglages communs à tous les écrans
wm-section-rules = Règles de fenêtres
    .description = Comment s'ouvrent et s'affichent les fenêtres qui correspondent
wm-section-layer-rules = Panneaux et superpositions
    .description = L’apparence de la barre, du dock, des fenêtres surgissantes et des autres surfaces du shell
wm-rules-namespace = Surface
wm-rules-blur-alpha-threshold = Seuil alpha du flou
wm-layer-lys-shell-bar = Barre
wm-layer-lys-shell-dock = Dock
wm-layer-lys-shell-wallpaper = Fond d’écran
wm-layer-lys-shell-launcher = Lanceur
wm-layer-lys-shell-notification-popup = Notifications surgissantes
wm-layer-lys-shell-osd = Indicateur de volume et de luminosité
wm-layer-lys-shell-power-menu = Menu d’alimentation
wm-layer-lys-shell-portal-dialog = Dialogues du portail
wm-layer-lys-shell-network-prompt = Connexion réseau
wm-layer-lys-shell-file-chooser = Sélecteur de fichiers
wm-layer-lys-shell-print = Dialogue d’impression
wm-layer-lys-shell-share-picker = Sélecteur de partage d’écran
wm-layer-lys-shell-screenshot-reading = Reconnaissance de texte
wm-layer-lys-shell-screenshot-thumbnail = Miniature de capture
wm-layer-lys-shell-color-picker = Pipette de couleur
wm-layer-lys-shell-region-overlay = Sélection de zone
wm-layer-lys-shell-window-pick = Sélecteur de fenêtre
wm-layer-lys-shell-quick-look = Aperçu rapide
wm-section-start = Démarrage
    .description = Ce qui démarre avec la session, et son environnement
wm-section-xwayland = Xwayland
    .description = Les applications X11
wm-section-palette = Palette
    .description = Les noms de couleurs que les autres clés peuvent utiliser

enum-wm-toggle-on = Activé
enum-wm-toggle-off = Désactivé
wm-status-not-running = Enregistré. Aucun lys-wm ne tourne ici ; le prochain le lira.
wm-status-partly-applied = Enregistré. lys-wm n'a pas appliqué toute sa configuration
wm-status-unreadable = Impossible de lire la configuration de lys-wm
wm-status-read-only = La configuration de lys-wm ne peut pas être modifiée ici, les modifications ne sont donc pas enregistrées
wm-status-not-applied = lys-wm n'a pas accepté la modification
wm-column-widths-unreadable = Les largeurs de colonne ne sont pas acceptées par lys-wm ; modifiez-les comme texte
wm-pointers-connected = Connectés : { $devices }
wm-pointers-device = { $name } ({ $kind })
wm-pointers-class-pointer = souris
wm-pointers-class-touchpad = pavé tactile
wm-pointers-class-trackpoint = trackpoint
wm-pointers-none = Aucune souris, aucun pavé tactile ni trackpoint n'est connecté.
wm-pointers-not-running = Aucun lys-wm ne tourne ici pour dire quels périphériques sont connectés, toutes les sections s'affichent donc.
wm-pointers-outdated = Le lys-wm en cours est plus ancien et ne dit pas quels périphériques sont connectés, toutes les sections s'affichent donc jusqu'à votre prochaine connexion.
wm-pointers-unreadable = Impossible de lire quels périphériques sont connectés, toutes les sections s'affichent donc
wm-section-devices = Périphériques individuels
    .description = Réglages qu'un périphérique garde pour lui
wm-input-devices = Chaque périphérique de pointage
    .description = Les réglages propres d'un périphérique l'emportent sur ceux de son type ci-dessus ; ce qu'il laisse vide les suit.
wm-input-devices-keyboard = Chaque clavier
    .description = La disposition propre d'un clavier l'emporte sur celle ci-dessus ; ce qu'il laisse vide la suit.
wm-device-absent = Non connecté
    .description = Ce périphérique garde ses propres réglages ; ils s'appliquent de nouveau quand il est connecté.
wm-device-forget = Oublier les réglages de ce périphérique
wm-devices-none = Aucun périphérique n'est connecté ni ne garde ses propres réglages.
wm-devices-not-running = Aucun lys-wm ne tourne ici pour dire quels périphériques sont connectés ; les périphériques ayant leurs propres réglages sont listés.
wm-devices-outdated = Le lys-wm en cours est plus ancien et ne dit pas quels périphériques sont connectés ; les périphériques ayant leurs propres réglages sont listés jusqu'à votre prochaine connexion.
wm-devices-unreadable = Impossible de lire quels périphériques sont connectés, seuls les périphériques ayant leurs propres réglages sont donc listés
wm-devices-reload = Rechercher à nouveau les périphériques
wm-rules-pick = Choisir une fenêtre…
wm-rules-picking = Cliquez sur la fenêtre pour laquelle créer une règle. Échap annule.
wm-rules-pick-none = Le clic n'a touché aucune fenêtre.
wm-rules-pick-gone = La fenêtre s'est fermée avant d'avoir pu être lue.
wm-rules-pick-unnamed = Cette fenêtre n'a ni identifiant d'application ni titre auquel correspondre.
wm-rules-pick-not-running = Aucun lys-wm ne tourne ici pour y choisir une fenêtre.
wm-rules-pick-failed = Impossible de choisir la fenêtre
wm-rules-applies-to = S’applique à
wm-rules-then = Alors
wm-rules-more-conditions = Plus de conditions
wm-rules-fewer-conditions = Moins de conditions
wm-rules-group-placement = Placement
wm-rules-group-appearance = Apparence
wm-rules-group-behaviour = Comportement
wm-rules-group-performance = Performances
wm-rules-add-effect = Ajouter un effet…
wm-rules-no-effects = Cette règle ne change encore rien : ajoutez un effet.
wm-rules-remove-effect = Retirer cet effet
wm-rules-enabled = Appliquer cette règle
wm-rules-apps-running = En cours d’exécution
wm-rules-border = Bordure
wm-rules-blur-look = Aspect du flou
wm-preview-windows = Aperçu des fenêtres
wm-preview-unreadable = L’aperçu ne peut pas dessiner { $setting } réglé sur { $value }.
wm-source-file = 
    .description = Défini dans le fichier de configuration de lys-wm

wm-gaps-inner = Espace intérieur
    .description = Pixels entre les fenêtres pavées
    .keywords = espacement, marge
wm-gaps-outer = Espace extérieur
    .description = Pixels entre les fenêtres en mosaïque et le bord de l'écran : un nombre pour tous les côtés, ou quatre pour haut, droite, bas et gauche
wm-borders-width = Largeur de bordure
    .description = En pixels ; 0 n'en dessine aucune
wm-borders-active = Bordure active
    .description = Une couleur, ou colors et angle pour un dégradé
wm-borders-inactive = Bordure inactive
    .description = Une couleur, ou colors et angle pour un dégradé
wm-decoration-rounding = Rayon des coins
    .description = En pixels
wm-decoration-active-opacity = Opacité active
    .description = L’opacité de la fenêtre active ; 100 % masque ce qui est derrière
wm-decoration-inactive-opacity = Opacité inactive
    .description = L’opacité des fenêtres inactives
wm-decoration-fullscreen-opacity = Opacité en plein écran
    .description = L’opacité d’une fenêtre en plein écran
wm-decoration-dim-inactive = Assombrir les fenêtres inactives
    .description = Assombrit toute fenêtre sans le focus
wm-decoration-dim-strength = Force de l'assombrissement
    .description = À quel point les fenêtres inactives s’assombrissent
wm-decoration-shadow-enabled = Ombres
    .description = Dessine une ombre sous les fenêtres
wm-decoration-shadow-range = Portée de l'ombre
    .description = En pixels
wm-decoration-shadow-render-power = Atténuation de l'ombre
    .description = De 1 à 4 ; plus haut s'estompe plus vite
wm-decoration-shadow-sharp = Ombres nettes
    .description = Sans bord adouci
wm-decoration-shadow-scale = Échelle de l'ombre
    .description = Au-dessus de 0, jusqu'à 1
wm-decoration-shadow-offset = Décalage de l'ombre
    .description = De combien l'ombre tombe à droite et sous la fenêtre, en pixels ; une valeur négative la déplace à gauche ou vers le haut
wm-shadow-offset-x = Vers la droite
wm-shadow-offset-y = Vers le bas
wm-decoration-shadow-color = Couleur de l'ombre
    .description = Une couleur de la palette, ou une couleur à vous ; aussi la couleur de l'ombre inactive si celle-ci n'est pas définie
wm-decoration-shadow-color-inactive = Couleur de l'ombre inactive
    .description = Une couleur de la palette, ou une couleur à vous
wm-decoration-blur-enabled = Flou
    .description = Floute derrière toute fenêtre translucide, pas seulement celles qui le demandent
    .keywords = verre dépoli, transparence, translucide
wm-decoration-blur-size = Taille du flou
    .description = En pixels
wm-decoration-blur-passes = Passes de flou
    .description = De 1 à 4
wm-decoration-blur-xray = Flou rayons X
    .description = Floute seulement le fond d'écran, pas les fenêtres dessous
wm-decoration-blur-tint = Teinte du flou
    .description = Une couleur de la palette, ou une couleur à vous
wm-decoration-blur-saturation = Saturation du flou
    .description = De 0 à 4 ; 1 ne change rien
wm-decoration-blur-brightness = Luminosité du flou
    .description = De 0 à 4 ; 1 ne change rien
wm-decoration-blur-contrast = Contraste du flou
    .description = De 0 à 4 ; 1 ne change rien
wm-decoration-blur-grain = Grain du flou
    .description = Bruit ajouté au flou ; 0 % n’en ajoute pas
wm-animations-enabled = Animations
    .description = Anime les fenêtres, les espaces de travail et les couches
wm-animations-reduced-motion = Mouvement réduit
    .description = Fondu au lieu de déplacement
    .keywords = accessibilité, mal des transports
wm-overview-blur = Flouter la vue d'ensemble
    .description = Floute ce qui se trouve derrière la vue d'ensemble
wm-overview-dim = Assombrissement de la vue d'ensemble
    .description = À quel point le bureau s’assombrit derrière la vue d’ensemble
wm-drag-preview-enabled = Aperçu du glissement
    .description = Montre où une fenêtre glissée atterrira
wm-drag-preview-opacity = Opacité de l'aperçu
    .description = L’opacité de l’aperçu
wm-drag-preview-blur = Flouter l'aperçu
    .description = Floute derrière l'aperçu
wm-drag-preview-snap-distance = Distance d'aimantation
    .description = En pixels depuis un bord
wm-autotile-enabled = Pavage automatique
    .description = Divise une fenêtre selon son côté le plus long
wm-autotile-ephemeral = Groupes éphémères
    .description = Un groupe d'une seule fenêtre se dissout
wm-autotile-min-trigger = Taille minimale pour diviser
    .description = En pixels
wm-autotile-divisor = Diviseur de division
    .description = Les fenêtres plus étroites que cette part de la sortie ne se divisent plus
wm-tabs-height = Hauteur de la barre d'onglets
    .description = En pixels
wm-tabs-padding = Marge de la barre d'onglets
    .description = En pixels
wm-tabs-text-height = Hauteur du texte des onglets
    .description = En pixels
wm-tabs-text-padding = Marge du texte des onglets
    .description = En pixels
wm-tabs-font = Police des onglets
    .description = Chemin d'un fichier de police ; vide utilise celle par défaut
wm-tabs-icon-theme = Thème d'icônes des onglets
    .description = Vide utilise celui par défaut
wm-input-keyboard-layout = Dispositions du clavier
    .description = Les dispositions avec lesquelles vous tapez, dans l'ordre où on passe de l'une à l'autre ; ajoutez-en une par son nom, y compris des variantes comme Danois (sans touches mortes)
    .keywords = disposition du clavier, langue, source de saisie
wm-input-sources-misaligned = Ces dispositions et variantes ne vont pas par paires, il y a plus de variantes que de dispositions : les deux sont donc affichées telles quelles ; choisissez une disposition ou une variante pour les redéfinir
wm-input-keyboard-variant = Variante du clavier
    .description = Variante XKB
wm-input-keyboard-options = Options du clavier
    .description = Options XKB, comme caps:escape
wm-input-keyboard-model = Modèle du clavier
    .description = Modèle XKB
wm-input-keyboard-rules = Règles du clavier
    .description = Règles XKB
wm-input-keyboard-repeat-rate = Vitesse de répétition
    .description = Touches par seconde
    .keywords = répétition des touches
wm-input-keyboard-repeat-delay = Délai de répétition
    .description = Millisecondes avant qu'une touche maintenue se répète
wm-input-pointer-natural-scroll = Défilement naturel
    .description = Le contenu suit les doigts
    .keywords = défilement inversé, molette
wm-input-pointer-middle-emulation = Émulation du clic milieu
    .description = Gauche et droite ensemble cliquent le milieu
wm-input-pointer-accel-profile = Profil d'accélération
    .description = Plat déplace le pointeur autant que l'appareil ; adaptatif l'accélère avec les gestes rapides
wm-input-pointer-accel-speed = Vitesse d'accélération
    .description = De -1 à 1
wm-input-pointer-accel-points = Courbe d'accélération personnalisée
    .description = La vitesse du pointeur à chaque palier de vitesse de l'appareil, à la place du profil
wm-input-pointer-scroll-factor = Vitesse de défilement
    .description = Au-dessus de 0, jusqu'à 100 ; 1 ne change rien
wm-input-trackpoint-natural-scroll = Défilement naturel
    .description = Le contenu suit les doigts
    .keywords = défilement inversé, molette
wm-input-trackpoint-middle-emulation = Émulation du clic milieu
    .description = Gauche et droite ensemble cliquent le milieu
wm-input-trackpoint-accel-profile = Profil d'accélération
    .description = Plat déplace le pointeur autant que l'appareil ; adaptatif l'accélère avec les gestes rapides
wm-input-trackpoint-accel-speed = Vitesse d'accélération
    .description = De -1 à 1
wm-input-trackpoint-accel-points = Courbe d'accélération personnalisée
    .description = La vitesse du pointeur à chaque palier de vitesse de l'appareil, à la place du profil
wm-input-trackpoint-scroll-factor = Vitesse de défilement
    .description = Au-dessus de 0, jusqu'à 100 ; 1 ne change rien
wm-input-trackpoint-scroll-method = Méthode de défilement
    .description = Comment le trackpoint fait défiler : avec un bouton maintenu, ou pas du tout
wm-input-touchpad-natural-scroll = Défilement naturel
    .description = Le contenu suit les doigts
    .keywords = défilement inversé, pavé tactile
wm-input-touchpad-middle-emulation = Émulation du clic milieu
    .description = Gauche et droite ensemble cliquent le milieu
wm-input-touchpad-accel-profile = Profil d'accélération
    .description = Plat déplace le pointeur autant que le doigt ; adaptatif l'accélère avec les gestes rapides
wm-input-touchpad-accel-speed = Vitesse d'accélération
    .description = De -1 à 1
wm-input-touchpad-accel-points = Courbe d'accélération personnalisée
    .description = La vitesse du pointeur à chaque palier de vitesse de l'appareil, à la place du profil
wm-input-touchpad-scroll-factor = Vitesse de défilement
    .description = Au-dessus de 0, jusqu'à 100 ; 1 ne change rien
wm-input-touchpad-tap = Toucher pour cliquer
    .description = Un toucher clique, sans enfoncer le pavé tactile
    .keywords = toucher pour cliquer, pavé tactile
wm-input-touchpad-drag-lock = Verrouillage du glissement
    .description = Un glissement au toucher survit au lever du doigt
wm-input-touchpad-disable-while-typing = Désactiver pendant la frappe
    .description = Ignore le pavé tactile un instant après chaque frappe
wm-input-touchpad-click-method = Méthode de clic
    .description = Comment un appui choisit le bouton : selon l'endroit touché ou le nombre de doigts
wm-input-touchpad-scroll-method = Méthode de défilement
    .description = Comment le pavé fait défiler : à deux doigts, par le bord ou avec un bouton maintenu
wm-binds = Raccourcis
    .description = Une liste de chord, action et flags ; une config sans aucun n'en a pas
wm-submaps = Sous-modes
    .description = Ensembles nommés de raccourcis
wm-gestures = Gestes
    .description = Glissements, pincements et appuis du pavé tactile
wm-outputs = Règles de sortie
    .description = Chaque sortie prend la première règle qui lui correspond
wm-color-management = Gestion des couleurs
    .description = Propose aux clients le protocole de gestion des couleurs
wm-tearing = Déchirement
    .description = Laisse les fenêtres qui le demandent se déchirer en plein écran
wm-gpu = Processeur graphique
    .description = Une carte ou un nœud de rendu à utiliser ; vide en choisit un
wm-lid-action = À la fermeture du capot
    .description = Ce que fait la fermeture du capot sur batterie sans écran externe branché : dormir comme le dit le mode de veille, veille, hibernation, veille hybride, veille puis hibernation, rien, ou ce que dit le réglage du capot du système
wm-rules = Règles
    .description = Une liste de correspondances et d'effets
wm-layer-rules = Règles
    .description = Chaque règle change l’apparence des surfaces du shell auxquelles elle s’applique
wm-autostart = Démarrage automatique
    .description = Commandes lancées une fois la session prête
wm-env = Environnement
    .description = Variables pour lys-wm et les applications qu’il lance ; un changement atteint les applications lancées ensuite, pas celles déjà ouvertes
wm-env-name-placeholder = Variable, comme GDK_BACKEND
wm-env-name-invalid = Un nom de variable ne contient que des lettres, des chiffres et _, et ne commence pas par un chiffre ; il n'est pas enregistré tant que ce n'est pas le cas
wm-env-moz-wayland = Firefox fonctionne sous Wayland
wm-env-qt-wayland = Les apps Qt fonctionnent sous Wayland
wm-env-gdk-wayland = Les apps GTK fonctionnent sous Wayland
wm-env-sdl-wayland = Les jeux SDL fonctionnent sous Wayland
wm-env-electron-wayland = Les apps Electron fonctionnent sous Wayland quand elles le peuvent
wm-env-java-tiling = Les apps Java dessinent correctement leurs fenêtres
wm-xwayland-enabled = Xwayland
    .description = Exécute les applications X11
wm-xwayland-zero-scaling = Mise à l'échelle nulle
    .description = Les applications X11 dessinent aux vrais pixels de l’écran au lieu d’être agrandies et floues ; elles paraissent petites sur un écran mis à l’échelle sauf si elles s’adaptent elles-mêmes
wm-palette = Palette
    .description = Couleurs nommées utilisables par les autres clés

## Structured keys
wm-section-gestures = Gestes
    .description = Les gestes du pavé tactile et ce qu'ils pilotent
wm-gestures-swipe = Balayages
    .description = Balayages du pavé tactile et ce que chacun pilote ou lance
wm-gestures-pinch = Pincements
    .description = Pincements du pavé tactile et ce que chacun pilote ou lance
wm-gestures-hold = Appuis maintenus
    .description = Doigts maintenus sur le pavé tactile et l'action de chacun
wm-gestures-distance = Distance des gestes
    .description = Unités du pavé tactile pour un balayage complet, environ 12 par millimètre
wm-card-number = Élément { $number }
wm-side-top = Haut
wm-side-right = Droite
wm-side-bottom = Bas
wm-side-left = Gauche
wm-border-add-color = Ajouter une couleur
wm-border-angle = Angle
wm-binds-action = Action
wm-binds-chord = Accord
wm-binds-flags = Options
wm-binds-cooldown = Délai de répit (ms)
wm-binds-description = Description
wm-binds-new = Nouveau raccourci
wm-binds-long-press = Appui long (ms)
wm-gestures-action = Action
wm-gestures-direction = Direction
wm-gestures-drive = Pilote
wm-gestures-fingers = Doigts
wm-gestures-modifiers = Modificateurs
wm-gestures-scope = Portée de la vue d'ensemble
wm-outputs-bitdepth = Profondeur de couleur
    .description = 8 ou 10 bits par canal ; 10 adoucit les dégradés sous l'éclairage nocturne
wm-outputs-disabled = Désactivé
wm-outputs-hdr = HDR
    .description = Piloter l'écran en HDR toujours, ou seulement pour un contenu HDR en plein écran
wm-outputs-hdr-peak = Luminosité de crête HDR
    .description = Avec le HDR : la luminosité de crête de l'écran en cd/m², si son EDID se trompe
wm-outputs-icc = Profil ICC
    .description = Un profil ICC matrice-courbes pour un écran SDR
wm-outputs-hot-corners = Coins actifs
    .description = Désactivé coupe tous les coins actifs sur cet écran ; Activé en change certains ici
wm-outputs-hot-corners-top-left = Coin supérieur gauche
wm-outputs-hot-corners-top-left-action = Action
wm-outputs-hot-corners-top-left-modifiers = Modificateurs
wm-outputs-hot-corners-top-right = Coin supérieur droit
wm-outputs-hot-corners-top-right-action = Action
wm-outputs-hot-corners-top-right-modifiers = Modificateurs
wm-outputs-hot-corners-bottom-left = Coin inférieur gauche
wm-outputs-hot-corners-bottom-left-action = Action
wm-outputs-hot-corners-bottom-left-modifiers = Modificateurs
wm-outputs-hot-corners-bottom-right = Coin inférieur droit
wm-outputs-hot-corners-bottom-right-action = Action
wm-outputs-hot-corners-bottom-right-modifiers = Modificateurs
wm-outputs-match = Correspondance
wm-outputs-mirror = Miroir
    .description = Un autre écran dont celui-ci affiche l'image au lieu de son propre bureau
wm-outputs-mode = Mode
wm-outputs-position = Position
wm-outputs-reserved = Espace réservé
    .description = Pixels logiques gardés libres des fenêtres en mosaïque et agrandies : haut, droite, bas, gauche
wm-outputs-scale = Échelle
wm-outputs-sdr-brightness = Luminosité SDR
    .description = Avec le HDR : la luminosité en cd/m² du blanc SDR
wm-outputs-shader = Shader
    .description = Un fragment shader pour l'image finale de l'écran
wm-outputs-transform = Rotation
    .description = Comment l'écran est tourné ou retourné
wm-outputs-vrr = Fréquence de rafraîchissement variable
    .description = Synchronisation adaptative : désactivée, toujours, ou seulement pour un jeu ou une vidéo en plein écran
wm-rules-animation = Animation
wm-rules-animation-in = Animation d'ouverture
wm-rules-animation-out = Animation de fermeture
wm-rules-app-id = ID d'application
wm-rules-block-out-from = Masquer des captures
wm-rules-blur = Flou
wm-rules-blur-look-brightness = Luminosité du flou
wm-rules-blur-look-contrast = Contraste du flou
wm-rules-blur-look-grain = Grain du flou
wm-rules-blur-look-refraction-amount = Intensité de la réfraction
wm-rules-blur-look-refraction-bezel = Biseau de la réfraction
wm-rules-blur-look-saturation = Saturation du flou
wm-rules-blur-look-specular-strength = Intensité du reflet
wm-rules-blur-look-specular-width = Largeur du reflet
wm-rules-blur-look-tint = Teinte du flou
wm-rules-border-active = Bordure active
wm-rules-border-inactive = Bordure inactive
wm-rules-border-width = Largeur de bordure
wm-rules-dim-around = Assombrir autour
wm-rules-dim-inactive = Assombrir si inactive
wm-rules-float = Flottante
wm-rules-mica = Mica
wm-rules-opacity = Opacité
wm-rules-size = Taille
wm-rules-tag = Étiquette
wm-rules-tearing = Déchirement
wm-rules-touch-gestures = Gestes tactiles
wm-rules-tile = Mosaïque
wm-rules-vrr = Fréquence de rafraîchissement variable
wm-rules-title = Titre
wm-rules-exclude-app-id = Sauf ID d'application
wm-rules-exclude-is-captured = Sauf capturée
wm-rules-exclude-is-floating = Sauf flottante
wm-rules-exclude-is-focused = Sauf focalisée
wm-rules-exclude-is-fullscreen = Sauf plein écran
wm-rules-exclude-is-urgent = Sauf urgente
wm-rules-exclude-initial-app-id = Sauf ID d'application initial
wm-rules-exclude-initial-title = Sauf titre initial
wm-rules-exclude-tag = Sauf étiquette
wm-rules-exclude-title = Sauf titre
wm-rules-exclude-xwayland = Sauf Xwayland
wm-rules-focus = Focus
wm-rules-fullscreen = Plein écran
wm-rules-group = Groupe
wm-rules-idle-inhibit = Empêcher la mise en veille
wm-rules-initial-app-id = ID d'application initial
wm-rules-initial-title = Titre initial
wm-rules-is-captured = Est capturée
wm-rules-is-floating = Est flottante
wm-rules-is-focused = Est focalisée
wm-rules-is-fullscreen = Est en plein écran
wm-rules-is-urgent = Est urgente
wm-rules-keep-aspect = Conserver les proportions
wm-rules-max-size = Taille maximale
wm-rules-min-size = Taille minimale
wm-rules-maximized = Maximisée
wm-rules-output = Sortie
wm-rules-pin = Épinglée
wm-rules-remember = Rouvrir là où elle était
wm-rules-above-layers = Afficher au-dessus des panneaux
wm-rules-position = Position
wm-rules-rounding = Rayon des coins
wm-rules-scroll-factor = Facteur de défilement
wm-rules-shadow = Ombre
wm-rules-suppress = Demandes ignorées
wm-rules-workspace = Espace de travail
wm-rules-xwayland = Xwayland
wm-section-focus = Focus
    .description = Ce qu'obtient une fenêtre qui demande le focus
wm-focus-on-activate = À l'activation
    .description = Donner le focus à une fenêtre qui le demande juste après que vous avez utilisé l'application qui l'a demandé, sinon la marquer urgente ; ou toujours la marquer urgente
wm-rules-on-activate = À l'activation
    .description = Ce qu'obtient cette fenêtre quand elle demande le focus : le focus, urgente, ou rien du tout
wm-section-app-shortcuts = Raccourcis des applications
    .description = Raccourcis que des applications ont déclarés par le portail, chacun déclenché par un raccourci global
wm-app-shortcuts = Raccourcis déclarés
    .description = Enregistrez une combinaison pour l'associer, Retour arrière pour la retirer
wm-app-shortcuts-none = Aucune application n'a encore déclaré de raccourci
wm-app-shortcuts-hotkey = L'application tient cette touche elle-même, choisie dans sa fenêtre de portail
wm-rules-content = Contenu
    .description = Ce que montre la fenêtre (photo, vidéo ou jeu), à la place de ce qu'elle déclare elle-même
wm-app-shortcuts-reload = Relire
wm-section-window-behavior = Comportement des fenêtres
    .description = Comment se comportent les fenêtres nouvelles, flottantes et en plein écran
wm-section-titlebars = Barres de titre
    .description = Barres avec boutons au-dessus des fenêtres flottantes
wm-section-mica = Mica
    .description = Un flou prononcé du fond d'écran derrière les fenêtres translucides
wm-section-hot-corners = Coins actifs
    .description = Ce que fait le pointeur poussé dans un coin de l'écran
wm-section-layout = Disposition
    .description = Comment un nouvel espace de travail dispose ses fenêtres
wm-section-cursor = Pointeur
    .description = Quand le pointeur se cache et comment le retrouver
wm-focus-follows-mouse = Le focus suit le pointeur
    .description = Survoler une fenêtre lui donne le focus ; souple attend que le pointeur entre dans une autre fenêtre
wm-focus-raise-on-hover = Élever au survol
    .description = Le focus au survol amène aussi une fenêtre flottante au premier plan
wm-focus-warp-pointer = Déplacer le pointeur avec le focus
    .description = Centrer le pointeur sur une fenêtre focalisée par raccourci, ou seulement au changement d'espace de travail
wm-focus-on-close = Focus après fermeture
    .description = Quelle fenêtre reçoit le focus quand celle qui l'avait se ferme
wm-fullscreen-new-window = Nouvelle fenêtre sur plein écran
    .description = Si une fenêtre ouverte au-dessus d'une fenêtre plein écran ou maximisée reste derrière, la remplace ou y met fin
wm-hold-opening = Attendre les voisines
    .description = Une nouvelle fenêtre attend jusqu'à 100 ms que les voisines redimensionnées se redessinent
wm-floating-step = Pas de déplacement flottant
    .description = Pixels dont un raccourci déplace une fenêtre flottante
wm-floating-popup-windows = Fenêtres surgissantes flottantes
    .description = Une fenêtre dont les décorations diffèrent de celles des autres fenêtres de son application, comme une fenêtre surgissante de navigateur ou une boîte de dialogue sans cadre, s'ouvre en flottant et sans barre de titre
wm-section-swallow = Absorption par le terminal
    .description = Un terminal se cache derrière la fenêtre qu'il ouvre jusqu'à ce qu'elle se ferme
wm-swallow-terminals = Terminaux qui absorbent
    .description = Une fenêtre lancée depuis l'un de ces terminaux prend sa place jusqu'à sa fermeture
wm-swallow-except-title = Titres qui n'absorbent jamais
    .description = Une expression régulière sur le titre de la nouvelle fenêtre ; les fenêtres correspondantes s'ouvrent à côté du terminal
wm-swallow-terminals-none = Aucun terminal n'absorbe les fenêtres qu'il lance
wm-swallow-terminals-add = Ajouter un terminal
wm-swallow-terminals-written = Un motif écrit à la main, qu'aucune liste de terminaux ne peut exprimer
wm-swallow-terminals-replace = Remplacer par une liste
wm-titlebars-floating = Afficher les barres de titre
    .description = Barres avec boutons au-dessus des fenêtres flottantes
wm-titlebars-height = Hauteur de la barre
    .description = Pixels, pris sur la fenêtre flottante
wm-titlebars-buttons = Boutons
    .description = Quels boutons la barre affiche, dans l'ordre
wm-titlebars-side = Côté des boutons
    .description = À quelle extrémité de la barre se trouvent les boutons
wm-titlebars-double-click = Double-clic
    .description = Ce que fait un double-clic sur la barre
wm-titlebars-active-background = Fond de barre de titre, active
    .description = Couleur : barre de titre, active
wm-titlebars-active-text = Texte de barre de titre, active
    .description = Couleur du texte : barre de titre, active
wm-titlebars-inactive-background = Fond de barre de titre, inactive
    .description = Couleur : barre de titre, inactive
wm-titlebars-inactive-text = Texte de barre de titre, inactive
    .description = Couleur du texte : barre de titre, inactive
wm-titlebars-urgent-background = Fond de barre de titre, urgente
    .description = Couleur : barre de titre, urgente
wm-titlebars-urgent-text = Texte de barre de titre, urgente
    .description = Couleur du texte : barre de titre, urgente
wm-tabs-active-background = Fond de onglet, active
    .description = Couleur : onglet, active
wm-tabs-active-text = Texte de onglet, active
    .description = Couleur du texte : onglet, active
wm-tabs-inactive-background = Fond de onglet, inactive
    .description = Couleur : onglet, inactive
wm-tabs-inactive-text = Texte de onglet, inactive
    .description = Couleur du texte : onglet, inactive
wm-tabs-urgent-background = Fond de onglet, urgente
    .description = Couleur : onglet, urgente
wm-tabs-urgent-text = Texte de onglet, urgente
    .description = Couleur du texte : onglet, urgente
wm-titlebars-lights-close = Couleur de Fermer
    .description = Couleur du point du bouton Fermer
wm-titlebars-lights-minimize = Couleur de Réduire
    .description = Couleur du point du bouton Réduire
wm-titlebars-lights-maximize = Couleur de Agrandir
    .description = Couleur du point du bouton Agrandir
wm-decoration-blur-live-tiled = Flou en direct des fenêtres en mosaïque
    .description = Flouter ce qui est derrière chaque fenêtre en mosaïque plutôt que le flou partagé
wm-decoration-blur-mica-enabled = Mica
    .description = Dessiner les fenêtres translucides sur un flou prononcé du fond d'écran
wm-decoration-blur-mica-size = Taille du flou mica
    .description = Distance entre les échantillons de flou, en pixels
wm-decoration-blur-mica-passes = Passes du flou mica
    .description = Chaque passe double la portée
wm-decoration-blur-mica-tint = Teinte mica
    .description = Couleur posée sur l'arrière-plan mica
wm-drag-preview-snap-windows = Aimanter aux fenêtres
    .description = Les fenêtres flottantes s'aimantent aussi à côté des autres ou alignées sur elles
wm-drag-preview-drag-switch-width = Zone de bascule au bord
    .description = Pixels au bord sans voisin où maintenir un glisser change d'espace de travail
wm-drag-preview-drag-switch-frames = Délai de bascule au bord
    .description = Images pendant lesquelles le glisser doit rester au bord
wm-hot-corners-corners = Coins
    .description = Choisissez un coin, puis ce que fait le pointeur poussé dedans
wm-hot-corners-top-left = En haut à gauche
    .description = Action quand le pointeur est poussé dans ce coin
wm-hot-corners-top-right = En haut à droite
    .description = Action quand le pointeur est poussé dans ce coin
wm-hot-corners-bottom-left = En bas à gauche
    .description = Action quand le pointeur est poussé dans ce coin
wm-hot-corners-bottom-right = En bas à droite
    .description = Action quand le pointeur est poussé dans ce coin
wm-hot-corners-corner-action = Action
    .description = Ce que fait le coin
wm-hot-corners-corner-modifiers = Touches maintenues
    .description = Touches à maintenir enfoncées
wm-hot-corners-pressure = Poussée dans le coin
    .description = Jusqu'où le pointeur doit pousser dans le coin
wm-hot-corners-fullscreen = Coins en plein écran
    .description = Les coins agissent aussi quand une fenêtre plein écran a le focus
wm-showdesktop-peek = Aperçu du bureau
    .description = Pourcentage de chaque fenêtre laissé visible quand le bureau est affiché
wm-switcher-open-delay = Délai du sélecteur de fenêtres
    .description = Millisecondes de maintien des touches avant l'affichage du sélecteur
wm-layout = Disposition des nouveaux espaces
    .description = Divisions et groupes d'onglets, ou une bande de colonnes défilante
wm-scroll-center = Centrer la colonne active
    .description = Quand la bande fait défiler la colonne active au centre
wm-input-keyboard-numlock = Verr Num activé
    .description = Activer Verr Num au démarrage et après chaque rechargement
wm-input-keyboard-sticky-keys = Touches rémanentes
    .description = Un modificateur tapé seul s'applique à la touche suivante ; deux fois il se verrouille
wm-input-keyboard-slow-keys = Touches lentes
    .description = Millisecondes de maintien d'une touche pour qu'elle compte ; 0 désactive
wm-input-pointer-tap = Taper pour cliquer
    .description = Un tapotement clique, sans appuyer
wm-input-pointer-drag-lock = Verrouillage du glisser
    .description = Le glisser continue après avoir levé le doigt
wm-input-pointer-disable-while-typing = Désactivé pendant la frappe
    .description = Ignorer l'appareil pendant la frappe
wm-input-pointer-disabled-on-external-mouse = Désactivé avec une souris
    .description = Désactiver cet appareil tant qu'un autre pointeur est branché
wm-input-pointer-left-handed = Pour gaucher
    .description = Inverser les boutons principal et secondaire
wm-input-pointer-click-method = Méthode de clic
    .description = Comment un clic est lu : zones de bouton ou nombre de doigts
wm-input-pointer-scroll-method = Méthode de défilement
    .description = Deux doigts, le bord ou un bouton maintenu
wm-input-pointer-scroll-button-lock = Le bouton de défilement bascule
    .description = Un clic sur le bouton de défilement l'active et le désactive
wm-input-pointer-tap-button-map = Boutons au tapotement
    .description = Quels boutons les tapotements à un, deux et trois doigts pressent
wm-input-touchpad-disabled-on-external-mouse = Désactivé avec une souris
    .description = Désactiver cet appareil tant qu'un autre pointeur est branché
wm-input-touchpad-left-handed = Pour gaucher
    .description = Inverser les boutons principal et secondaire
wm-input-touchpad-scroll-button-lock = Le bouton de défilement bascule
    .description = Un clic sur le bouton de défilement l'active et le désactive
wm-input-touchpad-tap-button-map = Boutons au tapotement
    .description = Quels boutons les tapotements à un, deux et trois doigts pressent
wm-input-trackpoint-tap = Taper pour cliquer
    .description = Un tapotement clique, sans appuyer
wm-input-trackpoint-drag-lock = Verrouillage du glisser
    .description = Le glisser continue après avoir levé le doigt
wm-input-trackpoint-disable-while-typing = Désactivé pendant la frappe
    .description = Ignorer l'appareil pendant la frappe
wm-input-trackpoint-disabled-on-external-mouse = Désactivé avec une souris
    .description = Désactiver cet appareil tant qu'un autre pointeur est branché
wm-input-trackpoint-left-handed = Pour gaucher
    .description = Inverser les boutons principal et secondaire
wm-input-trackpoint-click-method = Méthode de clic
    .description = Comment un clic est lu : zones de bouton ou nombre de doigts
wm-input-trackpoint-scroll-button-lock = Le bouton de défilement bascule
    .description = Un clic sur le bouton de défilement l'active et le désactive
wm-input-trackpoint-tap-button-map = Boutons au tapotement
    .description = Quels boutons les tapotements à un, deux et trois doigts pressent
wm-gestures-edge-width = Zone tactile du bord
    .description = Pixels depuis le bord où commence un balayage
wm-cursor-hide-while-typing = Masquer pendant la frappe
    .description = Masquer le pointeur pendant la frappe dans une fenêtre
wm-cursor-hide-after = Masquer à l'arrêt
    .description = Millisecondes sans mouvement avant de masquer le pointeur ; 0 jamais
wm-cursor-shake-to-find = Secouer pour trouver
    .description = Secouer la souris agrandit brièvement le pointeur
wm-hidden-frame-rate = Fréquence des fenêtres masquées
    .description = Images par seconde pour les fenêtres entièrement couvertes ou hors écran
wm-power-saver-frame-rate = Fréquence en économie d'énergie
    .description = Fréquence maximale avec le profil d'économie ; 0 désactive
wm-client-hotkeys = Raccourcis globaux des applications
    .description = Permettre aux applications des raccourcis globaux invisibles pour la fenêtre active
wm-side-all = Tous les côtés
wm-side-same = Identique sur tous les côtés
wm-side-window = Fenêtre
enum-wm-accel-profile-adaptive = Adaptative
enum-wm-accel-profile-flat = Plate
enum-wm-buttons-close = Fermer
enum-wm-buttons-maximize = Agrandir
enum-wm-buttons-minimize = Réduire
enum-wm-center-always = Toujours
enum-wm-center-never = Jamais
enum-wm-center-on-overflow = En cas de débordement
enum-wm-click-method-button_areas = Zones de bouton
enum-wm-click-method-clickfinger = Nombre de doigts
enum-wm-click-method-none = Aucune
enum-wm-double-click-float = Rendre flottante
enum-wm-double-click-maximize = Agrandir
enum-wm-follows-mouse-always = Toujours sous le pointeur
enum-wm-follows-mouse-loose = Quand le pointeur entre dans une autre fenêtre
enum-wm-follows-mouse-off = Cliquer pour activer
enum-wm-layout-scroll = Colonnes défilantes
enum-wm-layout-tree = Arbre de pavage
enum-wm-lid-action-auto = Automatique
enum-wm-lid-action-desktop = Comme le mode de veille
enum-wm-lid-action-hibernate = Hiberner
enum-wm-lid-action-hybrid-sleep = Veille hybride
enum-wm-lid-action-ignore = Ne rien faire
enum-wm-lid-action-logind = Laisser faire le système
enum-wm-lid-action-suspend = Mettre en veille
enum-wm-lid-action-suspend-then-hibernate = Veille puis hibernation
enum-wm-new-window-behind = S’ouvre derrière
enum-wm-new-window-exit = Quitte le plein écran
enum-wm-new-window-take_over = Prend le plein écran
enum-wm-on-activate-focus = L’activer
enum-wm-on-activate-urgent = La marquer urgente
enum-wm-on-close-next = La fenêtre suivante
enum-wm-on-close-under_pointer = La fenêtre sous le pointeur
enum-wm-scroll-method-edge = Bord
enum-wm-scroll-method-none = Aucun
enum-wm-scroll-method-on_button_down = Bouton maintenu
enum-wm-scroll-method-two_finger = Deux doigts
enum-wm-side-left = Gauche
enum-wm-side-right = Droite
enum-wm-tap-button-map-lmr = Gauche, milieu, droite
enum-wm-tap-button-map-lrm = Gauche, droite, milieu
enum-wm-warp-pointer-off = Jamais
enum-wm-warp-pointer-on_keyboard_focus = Quand le clavier déplace le focus
enum-wm-warp-pointer-on_workspace_switch = Au changement d’espace de travail
enum-wm-flags-locked = Fonctionne verrouillé
enum-wm-flags-repeating = Se répète en maintenant
enum-wm-flags-release = Au relâchement
enum-wm-flags-pass = Atteint aussi la fenêtre
enum-wm-flags-inhibit_proof = Fonctionne même si les raccourcis sont bloqués
enum-wm-scope-workspace = Cet espace de travail
enum-wm-scope-output = Cet écran
enum-wm-scope-app = Cette application
enum-wm-toggle-fullscreen = En plein écran seulement
enum-wm-vrr-off = Désactivé
enum-wm-vrr-on = Toujours
enum-wm-vrr-fullscreen = En plein écran seulement
enum-wm-transform-normal = Normale
enum-wm-transform-90 = Tournée de 90°
enum-wm-transform-180 = Tournée de 180°
enum-wm-transform-270 = Tournée de 270°
enum-wm-transform-flipped = Retournée
enum-wm-transform-flipped-90 = Retournée, tournée de 90°
enum-wm-transform-flipped-180 = Retournée, tournée de 180°
enum-wm-transform-flipped-270 = Retournée, tournée de 270°
enum-wm-content-none = Aucun
enum-wm-content-game = Jeu
enum-wm-content-photo = Photo
enum-wm-content-video = Vidéo
enum-wm-on-activate-ignore = L’ignorer
settings-nav-wm-keyboard = Clavier
settings-page-wm-keyboard = Clavier
settings-nav-wm-pointer = Souris et pavé tactile
settings-page-wm-pointer = Souris et pavé tactile
wm-section-typing = Saisie
    .description = La vitesse de répétition des touches maintenues et le Verr Num au démarrage
wm-section-keyboard-accessibility = Accessibilité
    .description = Des touches qui restent enfoncées ou attendent, pour taper une touche à la fois
wm-section-keyboard-model = Modèle de clavier
    .description = Le modèle et les règles de clavier pour lesquels les dispositions sont construites
wm-palette-new-name = Nom de la nouvelle couleur
wm-palette-add = Ajouter une couleur
wm-palette-reset = Revenir à la couleur de lys-wm
wm-palette-taken = Il existe déjà une couleur nommée { $name }
wm-palette-add-failed = La couleur { $name } n'a pas été ajoutée
wm-palette-reset-failed = La couleur { $name } n'a pas été réinitialisée

## What a bind does, by lys-wm action: $first is the first argument, or default without any; $args all of them; $rest all after the first
wm-action-focus = { $first ->
        [left] Focaliser la fenêtre de gauche
        [right] Focaliser la fenêtre de droite
        [up] Focaliser la fenêtre du dessus
        [down] Focaliser la fenêtre du dessous
       *[other] Focaliser { $args }
    }
wm-action-move = { $first ->
        [left] Déplacer la fenêtre vers la gauche
        [right] Déplacer la fenêtre vers la droite
        [up] Déplacer la fenêtre vers le haut
        [down] Déplacer la fenêtre vers le bas
       *[other] Déplacer la fenêtre { $args }
    }
wm-action-workspace = { $first ->
        [previous] Passer à l’espace de travail précédent
        [empty] Passer à un espace de travail libre
       *[other] Passer à l’espace de travail { $args }
    }
wm-action-movetoworkspace = { $first ->
        [previous] Déplacer la fenêtre vers l’espace de travail précédent
        [empty] Déplacer la fenêtre vers un espace de travail libre
       *[other] Déplacer la fenêtre vers l’espace de travail { $args }
    }
wm-action-focusoutput = { $first ->
        [left] Focaliser l’écran de gauche
        [right] Focaliser l’écran de droite
        [up] Focaliser l’écran du dessus
        [down] Focaliser l’écran du dessous
       *[other] Focaliser l’écran { $args }
    }
wm-action-movetooutput = { $first ->
        [left] Déplacer la fenêtre vers l’écran de gauche
        [right] Déplacer la fenêtre vers l’écran de droite
        [up] Déplacer la fenêtre vers l’écran du dessus
        [down] Déplacer la fenêtre vers l’écran du dessous
       *[other] Déplacer la fenêtre vers l’écran { $args }
    }
wm-action-moveworkspacetooutput = { $first ->
        [left] Déplacer l’espace de travail vers l’écran de gauche
        [right] Déplacer l’espace de travail vers l’écran de droite
        [up] Déplacer l’espace de travail vers l’écran du dessus
        [down] Déplacer l’espace de travail vers l’écran du dessous
       *[other] Déplacer l’espace de travail vers l’écran { $args }
    }
wm-action-swapworkspaces = Échanger les espaces de travail des écrans { $args }
wm-action-scratchpad = { $first ->
        [hide] Masquer le bloc-notes
       *[other] Basculer le bloc-notes { $rest }
    }
wm-action-movetoscratchpad = Déplacer la fenêtre vers le bloc-notes { $args }
wm-action-kill = Fermer la fenêtre
wm-action-focuswindow = Focaliser la fenêtre { $args }
wm-action-minimize = { $first ->
        [default] Réduire la fenêtre
       *[other] Réduire la fenêtre { $args }
    }
wm-action-restore = { $first ->
        [default] Restaurer la dernière fenêtre réduite
       *[other] Restaurer la fenêtre { $args }
    }
wm-action-overview = { $first ->
        [show] Afficher la vue d’ensemble
        [hide] Masquer la vue d’ensemble
       *[other] Basculer la vue d’ensemble
    }
wm-action-closewindow = Fermer la fenêtre { $args }
wm-action-dpms = { $first ->
        [on] Allumer les écrans
        [off] Éteindre les écrans
       *[other] Allumer ou éteindre les écrans
    }
wm-action-mirror = Dupliquer l’écran { $rest } sur l’écran { $first }
wm-action-unmirror = Arrêter la duplication sur l’écran { $args }
wm-action-primaryoutput = Faire de l’écran { $args } l’écran principal
wm-action-clearprimaryoutput = Ne garder aucun écran principal
wm-action-reload = Recharger la configuration
wm-action-dismissconfignotice = Fermer l’avis de configuration
wm-action-exit = Terminer la session
wm-action-nextlayout = Passer à la disposition de clavier suivante
wm-action-switchlayout = Passer à la disposition de clavier { $args }
wm-action-stickykeys = { $first ->
        [on] Activer les touches rémanentes
        [off] Désactiver les touches rémanentes
       *[other] Touches rémanentes { $args }
    }
wm-action-slowkeys = Régler les touches lentes à { $args } ms
wm-action-global = Raccourci d’application { $args }
wm-action-exec = Exécuter { $args }
wm-action-summon = Faire venir ou lancer { $first }
wm-action-copyprimary = Copier la sélection dans le presse-papiers
wm-action-launch = Lancer { $app }
wm-action-makegroup = { $first ->
        [h] Grouper la fenêtre côte à côte
        [v] Grouper la fenêtre en pile
        [tab] Grouper la fenêtre en onglets
       *[other] Grouper la fenêtre { $args }
    }
wm-action-setlayout = { $first ->
        [tree] Utiliser la disposition en mosaïque
        [scroll] Utiliser la disposition à défilement
       *[other] Définir la disposition { $args }
    }
wm-action-columnwidth = Définir la largeur de colonne { $args }
wm-action-consume = { $first ->
        [left] Déplacer la fenêtre dans la colonne de gauche
        [right] Déplacer la fenêtre dans la colonne de droite
       *[other] Déplacer la fenêtre dans la colonne { $args }
    }
wm-action-expel = Déplacer la fenêtre dans une colonne à part
wm-action-center = Centrer la colonne active
wm-action-columndisplay = { $first ->
        [stack] Empiler les fenêtres de la colonne
        [tab] Afficher la colonne en onglets
       *[other] Afficher la colonne en { $args }
    }
wm-action-changegroup = { $first ->
        [h] Disposer le groupe côte à côte
        [v] Disposer le groupe en pile
        [tab] Disposer le groupe en onglets
        [toggletab] Basculer les onglets du groupe
        [opposite] Tourner le groupe dans l’autre sens
       *[other] Modifier le groupe { $args }
    }
wm-action-focustab = { $first ->
        [prev] Focaliser l’onglet précédent
        [next] Focaliser l’onglet suivant
       *[other] Focaliser l’onglet { $args }
    }
wm-action-focusparent = Focaliser le groupe englobant
wm-action-focuschild = Refocaliser dans le groupe
wm-action-swap = { $first ->
        [left] Échanger la fenêtre avec celle de gauche
        [right] Échanger la fenêtre avec celle de droite
        [up] Échanger la fenêtre avec celle du dessus
        [down] Échanger la fenêtre avec celle du dessous
       *[other] Échanger la fenêtre { $args }
    }
wm-action-moveout = Sortir la fenêtre de son groupe
wm-action-equalize = { $first ->
        [all] Égaliser toutes les divisions
       *[other] Égaliser le groupe
    }
wm-action-locktab = { $first ->
        [on] Verrouiller le groupe d’onglets
        [off] Déverrouiller le groupe d’onglets
       *[other] Verrouiller ou déverrouiller le groupe d’onglets
    }
wm-action-submap = { $first ->
        [reset] Quitter le mode
       *[other] Entrer dans le mode { $args }
    }
wm-action-togglefloating = Rendre la fenêtre flottante ou en mosaïque
wm-action-place = { $first ->
        [left] Placer la fenêtre sur la moitié gauche
        [right] Placer la fenêtre sur la moitié droite
        [top] Placer la fenêtre sur la moitié haute
        [bottom] Placer la fenêtre sur la moitié basse
        [topleft] Placer la fenêtre dans le quart haut gauche
        [topright] Placer la fenêtre dans le quart haut droit
        [bottomleft] Placer la fenêtre dans le quart bas gauche
        [bottomright] Placer la fenêtre dans le quart bas droit
        [fill] Remplir l’écran avec la fenêtre
        [center] Centrer la fenêtre
        [restore] Remettre la fenêtre où elle était
       *[other] Placer la fenêtre { $args }
    }
wm-action-focusfloating = { $first ->
        [on] Focaliser les fenêtres flottantes
        [off] Focaliser les fenêtres en mosaïque
       *[other] Basculer le focus entre fenêtres flottantes et en mosaïque
    }
wm-action-fullscreen = { $first ->
        [on] Mettre la fenêtre en plein écran
        [off] Quitter le plein écran
       *[other] Basculer le plein écran
    }
wm-action-setprop = Définir la propriété de fenêtre { $args }
wm-action-showdesktop = { $first ->
        [on] Afficher le bureau
        [off] Rétablir les fenêtres
       *[other] Afficher ou masquer le bureau
    }
wm-action-swallow = { $first ->
        [on] Masquer le terminal dans la fenêtre
        [off] Afficher le terminal masqué
       *[other] Afficher ou masquer le terminal absorbé
    }
wm-action-pin = { $first ->
        [on] Épingler la fenêtre
        [off] Désépingler la fenêtre
       *[other] Épingler ou désépingler la fenêtre
    }
wm-action-maximize = { $first ->
        [on] Agrandir la fenêtre
        [off] Restaurer la taille de la fenêtre
       *[other] Basculer l’agrandissement
    }
wm-action-resizeactive = Redimensionner la fenêtre de { $args }
wm-action-movewindow = Faire glisser la fenêtre
wm-action-resizewindow = Redimensionner la fenêtre en la faisant glisser
wm-action-zoom = { $first ->
        [in] Zoom avant
        [out] Zoom arrière
        [reset] Réinitialiser le zoom
       *[other] Régler le zoom sur { $rest }
    }
wm-action-debug = Déboguer { $args }
wm-action-casttarget = { $first ->
        [window] Partager une fenêtre
        [output] Partager un écran
        [clear] Arrêter le partage
       *[other] Partager { $args }
    }
wm-action-focuslast = Focaliser la fenêtre précédente
wm-action-focusurgent = Focaliser la fenêtre qui demande l’attention
wm-action-cycle = { $first ->
        [next] Passer à la fenêtre suivante
        [prev] Passer à la fenêtre précédente
       *[other] Parcourir les fenêtres { $args }
    }
wm-action-switcher = { $first ->
        [next] Basculer vers la fenêtre suivante
        [prev] Basculer vers la fenêtre précédente
       *[other] Changer de fenêtre { $args }
    }
wm-binds-unknown-action = Action inconnue
    .description = lys-wm n’a aucune action de ce nom ; le raccourci est affiché tel qu’écrit
wm-binds-category-windows = Fenêtres
wm-binds-category-workspaces = Espaces de travail
wm-binds-category-layout = Disposition
wm-binds-category-apps = Applications
wm-binds-category-screenshots = Captures d’écran
wm-binds-category-media = Multimédia
wm-binds-category-system = Système
wm-binds-category-custom = Personnalisé
wm-binds-search = Rechercher des raccourcis, des actions ou des touches

## The arguments of a lys-wm action, by the form lys-wm describes
wm-action-pick = Choisir une action
wm-action-args-outside = Hors des formes de cette action
    .description = lys-wm décrit autrement les arguments de cette action ; modifiez-les en texte
enum-wm-arg-almostfill = Presque toute la surface
enum-wm-arg-centerthird = Tiers central
enum-wm-arg-default = Par défaut
enum-wm-arg-all = Tout
enum-wm-arg-app = Application active
enum-wm-arg-app_id = ID de l’application
enum-wm-arg-app_id-colon-id = Application et raccourci
enum-wm-arg-bottom = Moitié basse
enum-wm-arg-bottomleft = Bas gauche
enum-wm-arg-bottomright = Bas droite
enum-wm-arg-center = Centre
enum-wm-arg-clear = Rien
enum-wm-arg-command = Commande
enum-wm-arg-down = Bas
enum-wm-arg-dx = Variation de largeur (px)
enum-wm-arg-dy = Variation de hauteur (px)
enum-wm-arg-e-minus-n = Espace libre avant, tout écran
enum-wm-arg-e-plus-n = Espace libre après, tout écran
enum-wm-arg-empty = Premier libre
enum-wm-arg-ephemeral = Se dissout à une seule fenêtre
enum-wm-arg-factor = Facteur
enum-wm-arg-fake = Seulement dans sa tuile
enum-wm-arg-fill = Remplir
enum-wm-arg-follow = Suivre la fenêtre
enum-wm-arg-h = Côte à côte
enum-wm-arg-hide = Masquer
enum-wm-arg-id = ID de la fenêtre
enum-wm-arg-in = Zoom avant
enum-wm-arg-key = Propriété
enum-wm-arg-left = Gauche
enum-wm-arg-leftthird = Tiers gauche
enum-wm-arg-lefttwothirds = Deux tiers gauches
enum-wm-arg-m-minus-n = Espace libre avant, cet écran
enum-wm-arg-m-plus-n = Espace libre après, cet écran
enum-wm-arg-minus-n-percent = Plus étroit, en pourcentage
enum-wm-arg-minus-n-px = Plus étroit, en pixels
enum-wm-arg-ms = Millisecondes
enum-wm-arg-n = Nombre
enum-wm-arg-n-percent = Pourcentage de l’écran
enum-wm-arg-n-px = Pixels
enum-wm-arg-name = Nom
enum-wm-arg-next = Suivant
enum-wm-arg-off = Désactivé
enum-wm-arg-on = Activé
enum-wm-arg-opposite = Dans l’autre sens
enum-wm-arg-out = Zoom arrière
enum-wm-arg-output = Écran
enum-wm-arg-output-name = Écran
enum-wm-arg-plus-n-percent = Plus large, en pourcentage
enum-wm-arg-plus-n-px = Plus large, en pixels
enum-wm-arg-preset-next = Préréglage suivant
enum-wm-arg-preset-prev = Préréglage précédent
enum-wm-arg-prev = Précédent
enum-wm-arg-previous = Précédent
enum-wm-arg-reset = Réinitialiser
enum-wm-arg-restore = Où elle était
enum-wm-arg-right = Droite
enum-wm-arg-rightthird = Tiers droit
enum-wm-arg-righttwothirds = Deux tiers droits
enum-wm-arg-scroll = Défilement
enum-wm-arg-set = Définir
enum-wm-arg-show = Afficher
enum-wm-arg-stack = Empilé
enum-wm-arg-tab = Onglets
enum-wm-arg-toggle = Basculer
enum-wm-arg-toggle-name = Basculer
enum-wm-arg-toggletab = Basculer les onglets
enum-wm-arg-top = Moitié haute
enum-wm-arg-topleft = Haut gauche
enum-wm-arg-topright = Haut droite
enum-wm-arg-tree = Mosaïque
enum-wm-arg-up = Haut
enum-wm-arg-v = Empilé
enum-wm-arg-value = Valeur
enum-wm-arg-window = Fenêtre
enum-wm-arg-window-id = Fenêtre
enum-wm-arg-workspace = Espace de travail
enum-wm-arg-wrap = Boucler
wm-binds-clash-mode = { $label } dans le mode { $mode }
wm-binds-reset = Revenir au raccourci de lys-wm
wm-mode = Mode { $mode }
wm-mode-enter = Raccourci qui entre dans le mode { $mode }
wm-mode-rename = Renommer le mode
wm-mode-rename-confirm = Renommer
wm-mode-delete-button = Supprimer le mode
wm-mode-delete-title = Supprimer le mode { $mode } ?
wm-mode-delete-description = Ses raccourcis, et les raccourcis qui y entrent, sont supprimés aussi.
wm-mode-delete-confirm = Supprimer
wm-mode-add = Ajouter un mode
wm-mode-add-confirm = Ajouter
wm-mode-name = Nom
wm-mode-name-placeholder = Nom, comme resize
wm-mode-chord = Raccourci qui entre dans le mode
wm-mode-name-missing = Un mode a besoin d’un nom
wm-mode-name-reset = { $name } est ce qui fait quitter un mode à un raccourci, il ne peut donc pas en nommer un
wm-mode-name-taken = Un mode nommé { $name } existe déjà
wm-mode-chord-missing = Enregistrez le raccourci qui entre dans le mode
wm-mode-refused = lys-wm n'accepte pas cette modification
wm-mode-not-saved = La modification n'a pas été enregistrée
wm-mode-delete-failed = Impossible de supprimer le mode
wm-mode-unreachable = Aucun raccourci n’entre dans ce mode ; enregistrez-en un à côté de son nom
wm-section-refraction = Réfraction
    .description = Un verre flou qui courbe ce qui se trouve derrière lui près de ses bords
wm-section-specular = Reflet du bord
    .description = Un reflet le long du bord du verre flou, du côté tourné vers le pointeur
wm-decoration-blur-refraction = Réfraction
    .description = Courber l'arrière-plan près des bords des fenêtres floutées
wm-decoration-blur-refraction-bezel = Bord courbé
    .description = Jusqu'où, depuis le bord vers l'intérieur, l'arrière-plan se courbe, en pixels
wm-decoration-blur-refraction-amount = Intensité de la réfraction
    .description = Jusqu'où le verre regarde au-delà du bord, en pixels
wm-decoration-blur-specular = Reflet du bord
    .description = Éclairer le bord des fenêtres floutées
wm-decoration-blur-specular-strength = Luminosité du reflet
    .description = L'éclat du bord
wm-decoration-blur-specular-width = Largeur du reflet
    .description = En pixels
wm-scroll-presets = Largeurs de colonne
    .description = Les largeurs que parcourt le raccourci de largeur de colonne dans la disposition défilante, dans cet ordre
    .keywords = préréglages, columnwidth, défilement
wm-scroll-presets-share = Part de l'écran
wm-scroll-presets-pixels = Pixels
wm-scroll-presets-add = Ajouter une largeur
wm-scroll-presets-add-width = Ajouter une colonne de { $width } de large
wm-scroll-presets-remove = Retirer cette largeur
wm-section-touch-gestures = Gestes de l'écran tactile
    .description = Les balayages sur un écran tactile et ce qu'ils font
wm-gestures-touch = Balayages tactiles
    .description = Balayer depuis un bord, ou avec trois doigts ou plus n'importe où sur l'écran
wm-gestures-touch-add = Ajouter un balayage tactile
wm-gestures-touch-start = Commence
wm-gestures-touch-does = Fait
wm-gestures-touch-fingers-anywhere = Doigts n'importe où
wm-gestures-touch-fingers = Doigts
wm-gestures-touch-direction = Direction
wm-gestures-touch-run = Lancer une action
wm-gestures-touch-follow = Suivre les doigts
wm-gestures-touch-edge-title = { $edge ->
        [top] Balayer depuis le bord supérieur
        [bottom] Balayer depuis le bord inférieur
        [left] Balayer depuis le bord gauche
        [right] Balayer depuis le bord droit
       *[other] Balayer depuis un bord
    }
wm-gestures-touch-fingers-title = { $direction ->
        [left] Balayer à { $fingers } doigts vers la gauche
        [right] Balayer à { $fingers } doigts vers la droite
        [up] Balayer à { $fingers } doigts vers le haut
        [down] Balayer à { $fingers } doigts vers le bas
        [horizontal] Balayer à { $fingers } doigts sur le côté
        [vertical] Balayer à { $fingers } doigts vers le haut ou le bas
        [any] Balayer à { $fingers } doigts dans tous les sens
       *[other] Balayer à { $fingers } doigts
    }
enum-wm-edge-top = Bord supérieur
enum-wm-edge-bottom = Bord inférieur
enum-wm-edge-left = Bord gauche
enum-wm-edge-right = Bord droit
enum-wm-direction-left = Gauche
enum-wm-direction-right = Droite
enum-wm-direction-up = Haut
enum-wm-direction-down = Bas
enum-wm-direction-horizontal = Sur le côté
enum-wm-direction-vertical = Haut ou bas
enum-wm-direction-any = Tous les sens
enum-wm-drive-workspaces = Espaces de travail
enum-wm-drive-overview = Vue d'ensemble
enum-wm-drive-view = Faire défiler les colonnes
enum-wm-drive-move = Déplacer la fenêtre
enum-wm-drive-resize = Redimensionner la fenêtre
wm-input-pointer-scroll-button = Bouton de défilement
    .description = Le bouton maintenu pour faire défiler en déplaçant l'appareil
wm-input-touchpad-scroll-button = Bouton de défilement
    .description = Le bouton maintenu pour faire défiler en déplaçant l'appareil
wm-input-trackpoint-scroll-button = Bouton de défilement
    .description = Le bouton maintenu pour faire défiler en déplaçant l'appareil
wm-button-code = Code du bouton
    .description = Un autre bouton, par son code evdev (BTN_SIDE vaut 275)
enum-wm-scroll-button-back = Précédent
enum-wm-scroll-button-extra = Supplémentaire
enum-wm-scroll-button-forward = Suivant
enum-wm-scroll-button-left = Gauche
enum-wm-scroll-button-middle = Milieu
enum-wm-scroll-button-right = Droit
enum-wm-scroll-button-side = Latéral
enum-wm-scroll-button-task = Tâche
wm-preview-tabs = Aperçu de la barre d'onglets
wm-preview-tab-active = Active
wm-preview-tab-inactive = Autre fenêtre
wm-preview-tab-urgent = Demande l'attention
wm-tabs-font-built-in = La police propre à lys-wm
wm-tabs-font-unresolved = Aucun fichier de police de { $family } trouvé
wm-tabs-font-unreadable = lys-wm ne peut pas lire le fichier de police de { $family }
wm-tabs-font-file-unreadable = Le fichier de police ne peut pas être lu
wm-section-workspaces = Espaces de travail
    .description = Des règles pour certains espaces de travail, ou pour tous ceux qui correspondent
wm-section-scratchpads = Fenêtres d’appoint
    .description = Des fenêtres nommées, affichées et masquées par-dessus les autres avec un raccourci
wm-workspaces = Règles des espaces de travail
    .description = Un espace par son numéro, ou tous ceux qui correspondent, et leur apparence au démarrage
wm-workspace-number = Espace de travail { $number }
wm-workspaces-id = Numéro
wm-workspaces-match = Tous les espaces
wm-workspaces-name = Nom
wm-workspaces-output = Écran
wm-workspaces-default = Affiché en premier sur son écran
wm-workspaces-persistent = Conservé même vide
wm-workspaces-on-created-empty = Application à ouvrir quand il est créé vide
wm-workspaces-layout = Disposition
wm-workspaces-gaps-inner = Espace entre les fenêtres
wm-workspaces-gaps-outer = Espace aux bords de l’écran
wm-workspaces-borders-width = Largeur de bordure
wm-workspaces-rounding = Arrondi des coins
wm-workspaces-shadow = Ombre
wm-scratchpads = Fenêtres d’appoint
    .description = L’application et la taille de chaque fenêtre d’appoint ; un raccourci l’affiche ou la masque par son nom
wm-scratchpads-name = Nom de la fenêtre d’appoint
wm-scratchpads-exec = Application
wm-scratchpads-size = Taille
wm-scratchpads-hide-on-workspace-switch = Masquée au changement d’espace
wm-size-width = Largeur %
wm-size-height = Hauteur %
enum-wm-match-any = N’importe quel espace
enum-wm-match-single_tiled = Avec une seule fenêtre en mosaïque
enum-wm-match-fullscreen = Avec une fenêtre en plein écran
wm-section-animation-events = Animations du gestionnaire de fenêtres
    .description = Comment chaque animation de lys-wm se déplace ; une valeur vide suit l’animation au-dessus
wm-section-curves = Courbes d’animation
    .description = Vos propres courbes d’accélération, que les animations utilisent par leur nom
wm-animations-events = Animations
    .description = Si chaque animation est jouée, sa courbe, sa durée et son style
wm-animations-curves = Courbes
    .description = Une courbe dessinée ou un ressort chacune, nommée pour les animations
wm-animations-curves-name = Nom de la courbe
wm-animations-curves-shape = Forme
wm-curve-kind-bezier = Courbe
wm-curve-kind-spring = Ressort
wm-curve-canvas = Forme de la courbe ; faites glisser les deux poignées pour la modifier
wm-curve-x1 = Première poignée, temps
wm-curve-y1 = Première poignée, progression
wm-curve-x2 = Seconde poignée, temps
wm-curve-y2 = Seconde poignée, progression
wm-curve-stiffness = Raideur
wm-curve-damping = Amortissement
wm-curve-mass = Masse
wm-curve-presets = Partir de
wm-accel-curve-none = Le profil d'accélération décide comment le pointeur accélère
wm-accel-curve-start = Tracer une courbe personnalisée
wm-accel-curve-canvas = Vitesse du pointeur selon celle de l'appareil ; faites glisser un point vers le haut ou le bas pour le modifier
wm-accel-curve-step = Vitesse de l'appareil entre les points
wm-accel-curve-add = Ajouter un point
wm-accel-curve-remove = Retirer le dernier point
wm-accel-curve-stop = Utiliser le profil d'accélération
wm-curve-own = Vos courbes
wm-curve-linear = Linéaire
wm-curve-ease = Douce
wm-curve-ease_in = Douce au départ
wm-curve-ease_out = Douce à l’arrivée
wm-curve-ease_in_out = Douce au départ et à l’arrivée
wm-curve-spring = Ressort
wm-anim-column-enabled = Jouée
wm-anim-column-curve = Courbe
wm-anim-column-duration = Durée (ms)
wm-anim-column-style = Style
wm-anim-event-global = Tout
wm-anim-event-windows = Fenêtres
wm-anim-event-windows_move = Déplacer des fenêtres
wm-anim-event-windows_in = Ouvrir des fenêtres
wm-anim-event-windows_out = Fermer des fenêtres
wm-anim-event-windows_minimize = Réduire des fenêtres
wm-anim-event-snap = Aimanter des fenêtres
wm-anim-event-fade = Fondus
wm-anim-event-fade_in = Apparition
wm-anim-event-fade_out = Disparition
wm-anim-event-fade_switch = Changements de focus
wm-anim-event-fade_dim = Assombrissement
wm-anim-event-fade_shadow = Ombres
wm-anim-event-fade_snap = Aperçu de l’aimantation
wm-anim-event-workspaces = Changer d’espace de travail
wm-anim-event-layers = Panneaux et superpositions
wm-anim-event-layers_in = Apparition des panneaux
wm-anim-event-layers_out = Disparition des panneaux
wm-anim-event-borderangle = Dégradé de la bordure
wm-anim-event-zoom = Zoom
wm-anim-event-overview = Vue d’ensemble
wm-anim-event-scratchpad = Fenêtres d’appoint
wm-anim-style-popin = Surgir
wm-anim-style-slide = Glisser
wm-anim-style-slidevert = Glisser verticalement
wm-anim-style-fade = Fondu
wm-anim-style-once = Une fois
wm-anim-style-loop = En boucle
wm-anim-style-morph = Métamorphose
wm-anim-style-elastic = Élastique
wm-anim-style-goo = Visqueux
wm-anim-style-bud = Bourgeon
wm-anim-style-genie = Génie
wm-app-shortcuts-unreadable = Impossible de lire les raccourcis enregistrés
wm-devices-reading = Interrogation de lys-wm sur les périphériques connectés…
