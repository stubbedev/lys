### lysctl tray

tray-summary = De items die apps in het systeemvak zetten, en hun menu’s
tray-service = het systeemvak
tray-gone = verdwenen
tray-label-menu = Menu
tray-label-entry = Onderdeel
tray-label-enabled = Beschikbaar
tray-param-item = De ID of de titel van een item, zoals list ze toont
tray-error-no-item = geen enkel item in het systeemvak heet { $name }
tray-error-several-items =
    { $count ->
       *[other] { $count } items in het systeemvak heten { $name }; noem er een bij zijn ID
    }
tray-error-no-choice = geen enkele keuze heet { $name }
tray-error-several-choices =
    { $count ->
       *[other] { $count } keuzes heten { $name }; noem er een bij haar ID
    }

## list
tray-list = De items in het systeemvak weergeven
tray-list-help = Een item is { $active }, { $passive } als de app niets te melden heeft, of { $attention } als het om aandacht vraagt.
tray-list-empty = Het systeemvak is leeg.

## activate
tray-activate = Doen wat een klik op een item doet
tray-activate-help = Wat dat is, bepaalt de app. Een item met alleen een menu kan niet geactiveerd worden.

## menu
tray-menu = Weergeven wat er in het menu van een item gekozen kan worden
tray-menu-help = Een onderdeel van een submenu staat na de namen van de submenu’s waarin het zit. Een app kan zijn onderdelen opnieuw nummeren telkens wanneer het menu opengaat.
tray-menu-empty = Het menu is leeg.

## choose
tray-choose = Een onderdeel in het menu van een item kiezen
tray-choose-entry = De ID of het label van een onderdeel, zoals menu ze toont
tray-choose-example-1 = een onderdeel kiezen op zijn label

## watch
tray-watch = Elk item nu weergeven en telkens wanneer het verschijnt, verandert of verdwijnt
