### lysctl notification

notification-summary = The notifications, and do-not-disturb
notification-service = the notification service
notification-param-id = The ID of a notification, as list shows it
notification-param-summary = Its title, on one line
notification-param-body = What it says below the title
notification-param-app = The name of the app it comes from, instead of the program that sends it
notification-param-icon = The name of an icon, or the path of an image
notification-param-urgency = How much it matters
notification-label-arrived = Arrived
notification-label-summary = Summary
notification-label-body = Body
notification-label-actions = Actions
notification-label-notifications = Notifications
notification-label-on-screen = On screen
notification-label-dnd = Do not disturb
notification-label-because = Because
notification-label-until = Until
notification-until = until
notification-error-no-notification = there is no notification { $id }
notification-error-until-state = a time to end at turns do-not-disturb on, which goes with no other state than { $on }
notification-error-action = want KEY=LABEL, or a label
notification-error-timeout = the timeout { $timeout } is not longer than nothing
notification-error-no-action = it needs an action, which is a button to press
notification-error-unanswered = nobody pressed a button of the notification

## list
notification-list = List the notifications that arrived, newest first
notification-list-help = One that an app sends as transient shows once, and is not remembered.
notification-list-limit = How many notifications to list
notification-list-match = List only those with this text in their app, summary or body, in any case
notification-list-empty = There are no notifications.
notification-list-example-1 = list the last five that mention an invoice

## show
notification-show = Show a notification in full, with its actions

## status
notification-status = Show how many notifications there are, and do-not-disturb

## create
notification-create = Send a notification, and print its ID
notification-create-help = A critical one stays until it is dismissed, and passes do-not-disturb unless the settings keep it back.
notification-create-timeout = How long it stays, instead of as long as the settings say
notification-create-example-1 = tell that a backup is done
notification-create-example-2 = warn of a full disk

## ask
notification-ask = Send a notification with buttons, and print the key of the one that is pressed
notification-ask-help = A notification that is closed instead, or not answered in time, ends the command with status { $status }. { $default } is the key of a click on the notification itself.
notification-ask-timeout = How long to wait for an answer, instead of until there is one
notification-ask-action = A button, as KEY=LABEL or a label alone
notification-ask-example-1 = print yes or no
notification-ask-example-2 = wait a minute for a press

## invoke
notification-invoke = Pick an action of a notification, as a press on its button does
notification-invoke-help = The app that sent it has to be running still. { $default } is a click on the notification itself.
notification-invoke-action = The key of the action, as show prints it
notification-invoke-example-1 = open what notification 12 is about

## dismiss
notification-dismiss = Close notifications and forget them

## clear
notification-clear = Close every notification and forget them
notification-clear-confirm = Forget every notification for good?

## dnd
notification-dnd = Print, set or toggle do-not-disturb
notification-dnd-help = While it is on, notifications are remembered without being shown.
notification-dnd-state = Whether to be left alone, instead of printing it
notification-dnd-until = Turn it on until a time of day such as 17:30, or for a while such as 1h
notification-dnd-example-1 = turn it on, or off if it is on
notification-dnd-example-2 = turn it on until half past five
notification-dnd-example-3 = turn it on for 45 minutes

## watch
notification-watch = Print what status shows now, and whenever that changes

## incoming
notification-incoming = Print each notification that arrives
notification-incoming-help = One that replaces another is printed as well, under the same ID, but none that an app sends as transient.
