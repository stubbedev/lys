### lysctl tray

tray-summary = The items that apps put in the tray, and their menus
tray-service = the tray
tray-gone = gone
tray-label-menu = Menu
tray-label-entry = Entry
tray-label-enabled = Enabled
tray-param-item = The ID or the title of an item, as list shows them
tray-error-no-item = no tray item is called { $name }
tray-error-several-items =
    { $count ->
       *[other] { $count } tray items are called { $name }; name one of them by its ID
    }
tray-error-no-choice = no choice is called { $name }
tray-error-several-choices =
    { $count ->
       *[other] { $count } choices are called { $name }; name one of them by its ID
    }

## list
tray-list = List the items in the tray
tray-list-help = An item is { $active }, { $passive } when its app has nothing to tell, or asks for { $attention }.
tray-list-empty = The tray is empty.

## activate
tray-activate = Do what a click on an item does
tray-activate-help = What that is, its app decides. An item that only has a menu cannot be activated.

## menu
tray-menu = List what can be chosen in the menu of an item
tray-menu-help = An entry of a submenu is listed after the names of the submenus it is in. An app may number its entries anew whenever its menu opens.
tray-menu-empty = The menu is empty.

## choose
tray-choose = Choose an entry in the menu of an item
tray-choose-entry = The ID or the label of an entry, as menu shows them
tray-choose-example-1 = choose an entry by its label

## watch
tray-watch = Print each item now and when it comes, changes or goes
