### lysctl media

media-summary = Os leitores multimédia, e o que reproduzem
media-service = o serviço multimédia
media-param-player = O ID ou o nome de um leitor, tal como list os mostra, em vez do ativo
media-no-player = nenhum leitor
media-label-player = Leitor
media-label-artist = Artista
media-label-album = Álbum
media-label-length = Duração
media-label-loop = Repetição
media-label-shuffle = Aleatório
media-error-no-player = nenhum leitor se chama { $name }
media-error-several-players =
    { $count ->
       *[other] { $count } leitores chamam-se { $name }; indique um pelo seu ID
    }
media-error-not-position = { $value } não é uma posição como 90 ou 1m30s nem um passo como +10 ou -10
media-error-no-shuffle = { $player } não tem reprodução aleatória
media-error-no-loop = { $player } não tem modo de repetição
media-error-no-lyrics = lrclib.net não tem a letra de { $title } de { $artist }

## list
media-list = Listar os leitores e marcar o ativo
media-list-empty = Não há leitores.

## status
media-status = Mostrar um leitor e o que reproduz

## play, pause, toggle, stop, next, previous
media-play = Iniciar ou retomar a reprodução
media-pause = Pausar
media-toggle = Pausar um leitor que está a tocar, e pôr a tocar um que não está
media-stop = Parar a reprodução
media-next = Saltar para a faixa seguinte
media-previous = Voltar à faixa anterior

## position
media-position = Mostrar ou definir em que ponto da faixa está um leitor
media-position-help = Sem POSITION é mostrada, com a duração da faixa quando o leitor a indica. Um passo para no início e no fim da faixa.
media-position-position = A posição, como 90 ou 1m30s, ou um passo como +10 ou -10; um número simples é em segundos
media-position-example-1 = ir para um minuto e meio da faixa
media-position-example-2 = avançar 10 segundos
media-position-example-3 = recuar 10 segundos

## shuffle
media-shuffle = Mostrar ou definir se as faixas tocam por ordem aleatória
media-shuffle-help = Sem STATE é mostrado.
media-shuffle-state = Ativar, desativar ou alternar entre os dois
media-shuffle-example-1 = ativar, ou desativar se estiver ativo

## loop
media-loop = Mostrar ou definir o que um leitor repete
media-loop-help = Sem MODE é mostrado.
media-loop-mode = Não repetir nada, repetir a faixa ou a lista de reprodução
media-loop-example-1 = repetir a faixa

## use
media-use = Escolher o leitor ativo
media-use-help = O leitor ativo é aquele sobre o qual atuam as teclas multimédia e todas as operações que não indicam um leitor.
media-use-player = O ID ou o nome de um leitor, tal como list os mostra
media-use-example-1 = tornar o Spotify o leitor ativo

## lyrics
media-lyrics = Mostrar a letra da faixa que está a tocar
media-lyrics-help = Vem de lrclib.net, a quem é pedida pelo título, o artista, o álbum e a duração da faixa.

## watch
media-watch = Mostrar o que está a tocar agora, e sempre que isso mudar
media-watch-help = A duração da faixa é omitida, porque a de uma emissão em direto cresce sem parar; status mostra-a. Enquanto o leitor não está presente, é mostrado «{ media-no-player }» e a observação continua.
