### lysctl mail

mail-summary = O correio das contas: lê-lo, arquivá-lo e enviá-lo
mail-service = o serviço de correio
mail-client-service = o cliente de correio
mail-param-account = O nome, o endereço ou o id de uma conta
mail-param-any-account = { mail-param-account }; todas as contas se não for indicada
mail-param-message = O número de uma mensagem, tal como list e search o mostram
mail-param-messages = Os números das mensagens, tal como list e search os mostram
mail-param-unread = Só mensagens não lidas
mail-param-flagged = Só mensagens sinalizadas
mail-param-attachments = Só mensagens com anexos
mail-param-before = Só mensagens mais antigas do que esta, para continuar onde uma lista terminou
mail-param-limit = Quantas mensagens listar no máximo, até 500
mail-param-part = A parte de um anexo, tal como show a mostra
mail-param-any-part = { mail-param-part }; todos os anexos se não for indicada
mail-param-address = Um endereço, simples ou como em «Ann <ann@example.org>»
mail-param-attach = Um ficheiro a anexar, tantas vezes quantas forem precisas
mail-param-text = O que escrever
mail-param-html = O mesmo como página web, para quem lê o correio assim; precisa também do texto simples
mail-param-subject = O assunto
mail-param-cc = Um endereço que recebe uma cópia, tantas vezes quantas forem precisas
mail-param-bcc = Um endereço que recebe uma cópia sem que os outros o vejam, tantas vezes quantas forem precisas
mail-param-from-identities = O endereço de onde enviar; o primeiro de identities se não for indicado
mail-param-from-original = O endereço de onde enviar; aquele a que a mensagem chegou se não for indicado
mail-param-reply = A mensagem a que esta responde, juntando-se à sua conversa
mail-param-replaces = O rascunho que esta substitui, que é eliminado com os seus anexos
mail-param-all = Responder a todos os destinatários da mensagem
mail-label-id = Id
mail-label-error = Erro
mail-label-unread = Não lidas
mail-label-role = Função
mail-label-message = Mensagem
mail-label-from = De
mail-label-to = Para
mail-label-cc = Cc
mail-label-bcc = Bcc
mail-label-subject = Assunto
mail-label-part = Parte
mail-label-attachment = Anexo
mail-no-account = Nenhuma conta de correio está configurada.
mail-looking = à procura de correio novo
mail-unread = não lida
mail-flagged = sinalizada
mail-attachments = anexos
mail-saved = guardado
mail-sent = enviada
mail-opened = aberto no cliente de correio
mail-error-no-account = nenhuma conta se chama { $name }
mail-error-several-accounts = { $count ->
   *[other] { $count } contas chamam-se { $name }; indique uma pelo seu id
}
mail-error-no-account-set-up = nenhuma conta de correio está configurada
mail-error-which-account = { $count ->
   *[other] há { $count } contas; indique a que pretende
}
mail-error-no-folder = a conta { $account } não tem nenhuma pasta chamada { $name }
mail-error-find-message = encontrar a mensagem { $message }
mail-error-follow = seguir { $name }
mail-error-no-attachment = a mensagem { $message } não tem o anexo { $part }
mail-error-no-attachments = a mensagem { $message } não tem anexos
mail-error-find-folder = encontrar a pasta de destino
mail-error-save = guardar um anexo
mail-error-save-file = guardar o anexo { $file }
mail-error-not-one-address = { $value } não é um só endereço
mail-error-html-without-text = uma mensagem como página web precisa também do texto simples, para quem lê o correio assim
mail-error-no-identity = nenhuma conta envia a partir de { $address }

## accounts
mail-accounts = Listar as contas e como estão ligadas

## folders
mail-folders = Listar as pastas e quantas mensagens não lidas tem cada uma
mail-folders-empty = Não há pastas.

## identities
mail-identities = Listar os endereços a partir dos quais se envia correio
mail-identities-empty = Nenhuma conta envia correio.

## sync
mail-sync = Procurar correio novo agora
mail-sync-help = Regressa assim que as contas começam a procurar, não quando o correio já chegou.

## sign-in
mail-sign-in = Começar a iniciar sessão numa conta num navegador
mail-sign-in-help = Mostra o endereço da página onde iniciar sessão. A conta liga-se quando isso estiver feito lá; accounts mostra o seu estado.

## watch
mail-watch = Mostrar cada mensagem que chega
mail-watch-example-1 = mostrar um objeto JSON por linha para cada uma

## watch-unread
mail-watch-unread = Mostrar quantas mensagens não lidas tem uma pasta, sempre que isso muda
mail-watch-unread-help = folders mostra quantas tem cada uma agora.

## list
mail-list = Listar as mensagens mais recentes das caixas de entrada, ou de uma pasta
mail-list-folder = O nome de uma pasta, ou a sua função, como archive ou sent
mail-list-empty = Não há mensagens.
mail-list-example-1 = listar as mensagens não lidas de todas as caixas de entrada
mail-list-example-2 = listar as 50 mensagens mais recentes do arquivo de uma conta
mail-list-example-3 = listar as mensagens que se seguem à última de uma lista

## search
mail-search = Listar as mensagens que contêm certas palavras, das mais recentes para as mais antigas
mail-search-help = Cada palavra tem de estar na mensagem por inteiro.
mail-search-words = O que procurar
mail-search-empty = Nenhuma mensagem contém isso.

## thread
mail-thread = Listar as mensagens da conversa a que uma mensagem pertence
mail-thread-help = São listadas as primeiras { $limit }.

## show
mail-show = Mostrar uma mensagem
mail-show-help = É mostrada como texto, mesmo que tenha sido enviada como página web. Uma mensagem não lida continua por ler.

## envelope
mail-envelope = Mostrar quem enviou uma mensagem, a quem, quando e sobre o quê

## display
mail-display = Mostrar uma mensagem como o cliente de correio a mostra, com os cabeçalhos
mail-display-help = Os scripts são retirados. As imagens da web são omitidas a menos que sejam pedidas, o que indica ao remetente que a mensagem foi lida.
mail-display-remote = Obter as imagens da web

## raw
mail-raw = Mostrar uma mensagem tal como foi enviada, com os cabeçalhos
mail-raw-help = { ctl-content-help }
mail-raw-example-1 = guardar uma mensagem como ficheiro

## attachment
mail-attachment = Mostrar o conteúdo de um anexo
mail-attachment-help = { ctl-content-help }
mail-attachment-example-1 = guardar um anexo como ficheiro

## save
mail-save = Guardar os anexos de uma mensagem como ficheiros
mail-save-help = Um ficheiro que já exista é mantido, e o anexo recebe um número a seguir ao nome.
mail-save-into = A pasta de destino; a atual se não for indicada
mail-save-empty = Nada foi guardado.
mail-save-example-1 = guardar lá todos os anexos
mail-save-example-2 = guardar aqui um anexo

## mark
mail-mark = Marcar mensagens como lidas, não lidas, sinalizadas ou não sinalizadas
mail-mark-mark = Como marcá-las
mail-mark-example-1 = marcar duas mensagens como lidas
mail-marked-read = { $count ->
    [one] { $count } mensagem marcada como lida
   *[other] { $count } mensagens marcadas como lidas
}
mail-marked-unread = { $count ->
    [one] { $count } mensagem marcada como não lida
   *[other] { $count } mensagens marcadas como não lidas
}
mail-marked-flagged = { $count ->
    [one] { $count } mensagem sinalizada
   *[other] { $count } mensagens sinalizadas
}
mail-marked-unflagged = { $count ->
    [one] sinalização retirada de { $count } mensagem
   *[other] sinalização retirada de { $count } mensagens
}

## archive, trash, junk, move
mail-archive = Mover mensagens para o arquivo
mail-trash = Mover mensagens para o lixo
mail-junk = Mover mensagens para a pasta de lixo eletrónico
mail-move = Mover mensagens para uma pasta da sua conta
mail-move-folder = O nome da pasta, tal como folders o mostra
mail-move-example-1 = devolver uma mensagem à caixa de entrada
mail-moved = { $count ->
    [one] { $count } mensagem movida { $folder ->
        [archive] para o arquivo
        [trash] para o lixo
        [junk] para o lixo eletrónico
       *[other] para { $folder }
    }
   *[other] { $count } mensagens movidas { $folder ->
        [archive] para o arquivo
        [trash] para o lixo
        [junk] para o lixo eletrónico
       *[other] para { $folder }
    }
}

## delete
mail-delete = Eliminar mensagens de vez, sem passar pelo lixo
mail-delete-confirm = { $count ->
    [one] Eliminar { $count } mensagem de vez?
   *[other] Eliminar { $count } mensagens de vez?
}
mail-deleted = { $count ->
    [one] { $count } mensagem eliminada
   *[other] { $count } mensagens eliminadas
}

## send
mail-send = Enviar uma mensagem
mail-send-help = É enviada tal como está, sem uma janela para a rever; compose abre uma.
mail-send-example-1 = enviar um ficheiro
mail-send-example-2 = enviar o conteúdo de um ficheiro
mail-send-confirm = Enviar { $subject } para { $to }?

## send-reply
mail-send-reply = Enviar uma resposta a uma mensagem
mail-send-reply-help = A mensagem é citada por baixo do texto. A resposta é enviada tal como está, sem uma janela para a rever; reply abre uma.
mail-send-reply-example-1 = responder a todos os destinatários da mensagem
mail-send-reply-confirm = Enviar uma resposta à mensagem { $message }?
mail-send-reply-confirm-all = Enviar uma resposta a todos os destinatários da mensagem { $message }?

## send-forward
mail-send-forward = Reencaminhar uma mensagem com os seus anexos
mail-send-forward-help = A mensagem fica por baixo do texto. É enviada tal como está, sem uma janela para a rever; forward abre uma.
mail-send-forward-example-1 = passar uma mensagem a outra pessoa
mail-send-forward-confirm = Reencaminhar a mensagem { $message } para { $to }?

## drafts
mail-drafts = Listar os rascunhos, dos mais recentes para os mais antigos
mail-drafts-empty = Não há rascunhos.

## draft
mail-draft = Mostrar um rascunho
mail-draft-help = open abre-o no cliente de correio, para o continuar.
mail-draft-message = O número de um rascunho, tal como drafts o mostra

## save-draft
mail-save-draft = Guardar uma mensagem como rascunho, sem a enviar
mail-save-draft-example-1 = começar uma mensagem para continuar mais tarde
mail-save-draft-example-2 = reescrever um rascunho de raiz

## compose
mail-compose = Abrir uma mensagem nova no cliente de correio
mail-compose-text = Com o que começar a mensagem
mail-compose-example-1 = começar uma mensagem com um ficheiro

## open
mail-open = Abrir uma mensagem no cliente de correio
mail-open-help = Um rascunho abre-se para continuar a ser escrito.

## reply
mail-reply = Começar uma resposta no cliente de correio

## forward
mail-forward = Começar a reencaminhar uma mensagem no cliente de correio
