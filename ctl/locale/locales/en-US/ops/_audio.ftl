### lysctl audio

audio-summary = The volume, the mute, the sound devices and the apps that play
audio-service = the audio service
audio-muted = muted
audio-unmuted = unmuted
audio-none = none
audio-param-device = The name or the description of a device, as list shows them
audio-param-app = The name of an app, or its ID as apps shows it when there are several
audio-param-input = The input (microphone) instead of the output (speakers)
audio-label-card = Card
audio-error-no-output = no output is called { $name }
audio-error-several-outputs =
    { $count ->
       *[other] { $count } outputs are called { $name }; name one of them by its name
    }
audio-error-no-input = no input is called { $name }
audio-error-several-inputs =
    { $count ->
       *[other] { $count } inputs are called { $name }; name one of them by its name
    }
audio-error-no-default-output = there is no default output
audio-error-no-default-input = there is no default input
audio-error-no-app = no app is called { $name }
audio-error-several-apps =
    { $count ->
       *[other] { $count } apps are called { $name }; name one of them by its ID
    }
audio-error-no-card = no card is called { $name }
audio-error-several-cards =
    { $count ->
       *[other] { $count } cards are called { $name }; name one of them by its name
    }
audio-error-device-and-app = name a device or an app, not both

## status
audio-status = Show the device in use, or another, and how it is set

## volume
audio-volume = Print or set the volume
audio-volume-help = Without LEVEL the volume is printed. A mute stays as it is.
audio-volume-level = The level from 0 to 100, or a step such as +5 or -10
audio-volume-example-1 = set the output to 50%
audio-volume-example-2 = raise it by 5 points
audio-volume-example-3 = lower the microphone by 10 points
audio-volume-example-4 = set what Firefox plays to 30%

## mute
audio-mute = Print or set the mute
audio-mute-help = Without STATE the mute is printed.
audio-mute-state = Mute, unmute, or switch between the two
audio-mute-example-1 = mute the output, or unmute it
audio-mute-example-2 = mute the microphone

## list
audio-list = List the devices and mark the one in use
audio-list-empty = There are no devices.

## use
audio-use = Choose the device to use
audio-use-example-1 = play through that device

## watch
audio-watch = Print the device in use and its volume, now and when they change

## apps
audio-apps = List the apps that play or record
audio-apps-empty = No app is on a device.

## move
audio-move = Move an app to another device
audio-move-example-1 = play what Firefox plays through that device

## cards
audio-cards = List the sound cards and the profile of each
audio-cards-empty = There are no sound cards.

## profile
audio-profile = Print or set the profile of a sound card
audio-profile-help = Without PROFILE it is printed. The profiles are those that what is plugged in allows.
audio-profile-card = The name or the description of a card, as cards shows them
audio-profile-profile = The profile to switch to
