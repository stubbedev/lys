### lysctl audio

audio-summary = O volume, o silêncio, os dispositivos de som e as aplicações que reproduzem
audio-service = o serviço de áudio
audio-muted = sem som
audio-unmuted = com som
audio-none = nenhum
audio-param-device = O nome ou a descrição de um dispositivo, tal como list os mostra
audio-param-app = O nome de uma aplicação, ou o seu ID tal como apps o mostra quando há várias
audio-param-input = A entrada (microfone) em vez da saída (altifalantes)
audio-label-card = Placa
audio-error-no-output = nenhuma saída se chama { $name }
audio-error-several-outputs =
    { $count ->
       *[other] { $count } saídas chamam-se { $name }; indique uma pelo seu nome
    }
audio-error-no-input = nenhuma entrada se chama { $name }
audio-error-several-inputs =
    { $count ->
       *[other] { $count } entradas chamam-se { $name }; indique uma pelo seu nome
    }
audio-error-no-default-output = não há uma saída predefinida
audio-error-no-default-input = não há uma entrada predefinida
audio-error-no-app = nenhuma aplicação se chama { $name }
audio-error-several-apps =
    { $count ->
       *[other] { $count } aplicações chamam-se { $name }; indique uma pelo seu ID
    }
audio-error-no-card = nenhuma placa se chama { $name }
audio-error-several-cards =
    { $count ->
       *[other] { $count } placas chamam-se { $name }; indique uma pelo seu nome
    }
audio-error-device-and-app = indique um dispositivo ou uma aplicação, não ambos

## status
audio-status = Mostrar o dispositivo em uso, ou outro, e como está configurado

## volume
audio-volume = Mostrar ou definir o volume
audio-volume-help = Sem LEVEL, o volume é mostrado. O silêncio fica como está.
audio-volume-level = O nível de 0 a 100, ou um passo como +5 ou -10
audio-volume-example-1 = pôr a saída a 50%
audio-volume-example-2 = aumentá-lo 5 pontos
audio-volume-example-3 = baixar o microfone 10 pontos
audio-volume-example-4 = pôr o que o Firefox reproduz a 30%

## mute
audio-mute = Mostrar ou definir o silêncio
audio-mute-help = Sem STATE, o silêncio é mostrado.
audio-mute-state = Silenciar, repor o som ou alternar entre os dois
audio-mute-example-1 = silenciar a saída, ou repor o som
audio-mute-example-2 = silenciar o microfone

## list
audio-list = Listar os dispositivos e marcar o que está em uso
audio-list-empty = Não há dispositivos.

## use
audio-use = Escolher o dispositivo a usar
audio-use-example-1 = reproduzir através desse dispositivo

## watch
audio-watch = Mostrar o dispositivo em uso e o seu volume, agora e quando mudam

## apps
audio-apps = Listar as aplicações que reproduzem ou gravam
audio-apps-empty = Nenhuma aplicação está num dispositivo.

## move
audio-move = Mover uma aplicação para outro dispositivo
audio-move-example-1 = reproduzir o que o Firefox reproduz através desse dispositivo

## cards
audio-cards = Listar as placas de som e o perfil de cada uma
audio-cards-empty = Não há placas de som.

## profile
audio-profile = Mostrar ou definir o perfil de uma placa de som
audio-profile-help = Sem PROFILE, é mostrado. Os perfis são os que o que está ligado permite.
audio-profile-card = O nome ou a descrição de uma placa, tal como cards os mostra
audio-profile-profile = O perfil para o qual mudar
