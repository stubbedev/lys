### lysctl file

file-summary = O lixo, as unidades, as localizações de rede e a procura de ficheiros
file-service-drives = o serviço de unidades
file-location-help = Uma localização é um caminho, ou algo como sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ ou mtp://1-3/ para o que está noutro lado.
file-param-password = A palavra-passe do servidor, em vez da que o gestor de ficheiros guardou
file-param-file-or-folder = Um ficheiro ou uma pasta
file-param-drive = O nome de uma unidade, o seu dispositivo ou onde está montada
file-label-drive = Unidade
file-label-mounted-at = Montada em
file-label-target = Destino
file-label-from = Origem
file-label-trashed = No lixo desde
file-transferred = { $count ->
    [one] { $count } ficheiro para { $to }
   *[other] { $count } ficheiros para { $to }
}
file-skipped = { $count ->
    [one] { $count } ignorado
   *[other] { $count } ignorados
}
file-written = { $size } em { $path }
file-deleted = { $count ->
    [one] { $count } ficheiro eliminado
   *[other] { $count } ficheiros eliminados
}
file-error-no-location = { $value } não é uma localização
file-error-find = encontrar { $value }
file-error-part = ler uma parte a partir de 0 e de até { $longest } bytes
file-error-too-long = restam mais de { $longest } bytes; leia uma parte com esse tamanho
file-error-is-folder = { $path } é uma pasta
file-error-read = ler { $path }
file-error-not-regular = { $path } não é um ficheiro com conteúdo próprio
file-error-not-folder = { $path } não é uma pasta
file-error-no-home = não há pasta pessoal
file-error-connect = ligar a { $server }
file-error-auth = { $detail }; indique a palavra-passe ou deixe o gestor de ficheiros guardá-la
file-error-host-key = { $detail }; ligue-se primeiro com o gestor de ficheiros para confiar nele
file-error-certificate = { $detail }; ligue-se antes com o gestor de ficheiros para confiar nele
file-error-limit = o limite { $limit } não está entre 1 e { $longest }
file-error-no-drive = nenhuma unidade se chama { $name }
file-error-several-drives = { $count ->
    [one] { $count } unidades chamam-se { $name }; indique uma delas pelo seu dispositivo
   *[other] { $count } unidades chamam-se { $name }; indique uma delas pelo seu dispositivo
}
file-error-encrypted = { $drive } está cifrada; indique a sua frase-passe
file-error-not-removable = { $drive } não é uma unidade para desligar; file unmount desmonta-a
file-error-no-shell = a shell, que chega a { $drive }, não está em execução
file-error-drive-gone = { $drive } já não está lá
file-error-busy = { $detail } por { $holders }
file-error-no-trashed = nenhum ficheiro do lixo se chama { $name }
file-error-several-trashed = { $count ->
    [one] { $count } ficheiros do lixo chamam-se { $name }; indique um deles pelo seu nome no lixo
   *[other] { $count } ficheiros do lixo chamam-se { $name }; indique um deles pelo seu nome no lixo
}
file-error-holds-unreachable = { $location } contém ficheiros que não devem ser alcançados
file-error-trash-unreachable = o lixo contém ficheiros que não devem ser alcançados

## search
file-search = Encontrar ficheiros pelas palavras dos seus nomes
file-search-help = A melhor correspondência vem primeiro, os ficheiros usados recentemente antes dos restantes. Caches, resultados de compilação e outras unidades ficam de fora.
file-search-word = Uma parte do nome, em maiúsculas ou minúsculas
file-search-in = A pasta onde procurar; se não for indicada, a pasta pessoal
file-search-limit = O número máximo de ficheiros a listar
file-search-hidden = Procurar também nos ficheiros ocultos
file-search-empty = Nenhum ficheiro se chama assim.
file-search-example-1 = encontrar os nomes com as duas palavras

## open
file-open = Abrir ficheiros ou ligações com a aplicação adequada
file-open-help = app default indica que aplicação é, e app openers que outras existem.
file-open-target = Um ficheiro ou uma ligação
file-open-app = O ID ou o nome da aplicação a usar
file-open-example-1 = abrir uma imagem com outra aplicação

## reveal
file-reveal = Mostrar ficheiros selecionados no gestor de ficheiros

## list
file-list = Listar uma pasta, também num servidor ou num telemóvel
file-list-help = ls faz o mesmo para uma pasta deste computador. { file-location-help }
file-list-location = A pasta a listar
file-list-empty = A pasta está vazia.
file-list-example-1 = listar uma pasta num servidor
file-list-example-2 = iniciar sessão com a palavra-passe de um ficheiro

## read
file-read = Mostrar um ficheiro, também num servidor ou num telemóvel
file-read-help = cat faz o mesmo para um ficheiro deste computador. { ctl-content-help } De um ficheiro com mais de { $mebibytes } MiB é lida uma parte, indicada por um deslocamento e um tamanho; copy leva-o inteiro. { file-location-help }
file-read-location = O ficheiro a ler
file-read-offset = Quantos bytes saltar
file-read-length = O máximo de bytes a ler; se não for indicado, tudo o que resta
file-read-example-1 = mostrar um ficheiro num servidor
file-read-example-2 = mostrar uma parte de um ficheiro

## write
file-write = Escrever um texto num ficheiro
file-write-help = Substitui de uma vez tudo o que o ficheiro continha: quem o ler obtém o texto antigo ou o novo. As pastas necessárias são criadas.
file-write-text = O que escrever
file-write-path = O ficheiro a escrever
file-write-confirm = Escrever { $size } em { $path }, em vez do que contém?
file-write-example-1 = escrever o que outro ficheiro contém

## copy and move
file-transfer-to = A pasta onde os colocar
file-transfer-existing = O que fazer quando um nome já existe
file-transfer-confirm = Substituir o que tem o mesmo nome em { $to }?
file-transfer-example-1 = enviar um ficheiro para um servidor
file-transfer-example-2 = trazer as fotografias de um telemóvel
file-copy = Copiar ficheiros para ou de um servidor, um telemóvel ou uma unidade
file-copy-help = cp faz o mesmo entre duas pastas deste computador. Nada do que lá está é substituído, a não ser que o existente deva ser substituído. { file-location-help }
file-move = Mover ficheiros para ou de um servidor, um telemóvel ou uma unidade
file-move-help = mv faz o mesmo entre duas pastas deste computador. O que não pode ser mudado de nome é copiado inteiro antes de o original ser removido. Nada do que lá está é substituído, a não ser que o existente deva ser substituído. { file-location-help }

## trash
file-trash = Pôr ficheiros no lixo
file-trash-help = Cada um vai para o lixo da unidade onde está, e restore devolve-o.

## list-trash
file-list-trash = Listar o que está no lixo de cada unidade
file-list-trash-empty = O lixo está vazio.

## restore
file-restore = Devolver ficheiros do lixo para onde estavam
file-restore-help = Nada do que entretanto lá estiver é substituído.
file-restore-file = O seu nome no lixo, tal como list-trash o mostra, ou o caminho que tinha

## empty-trash
file-empty-trash = Eliminar de vez tudo o que está no lixo
file-empty-trash-confirm = Eliminar de vez tudo o que está no lixo?

## list-drives
file-list-drives = Listar as unidades e os telemóveis e marcar os montados
file-list-drives-empty = Nenhuma unidade está ligada.

## mount
file-mount = Montar uma unidade, desbloqueando-a se estiver cifrada
file-mount-passphrase = O que desbloqueia uma unidade cifrada
file-mount-example-1 = montar uma unidade pelo seu nome
file-mount-example-2 = pedir a frase-passe e montar uma unidade cifrada

## unmount
file-unmount = Desmontar uma unidade, que continua ligada

## eject
file-eject = Desmontar uma unidade e desligá-la, para a retirar

## watch
file-watch = Mostrar cada unidade agora e quando for ligada, montada ou retirada
