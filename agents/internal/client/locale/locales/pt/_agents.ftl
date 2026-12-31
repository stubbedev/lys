agents-title = Agentes
agents-sessions = Projetos e sessões
agents-untitled = Nova sessão
agents-works = A trabalhar
agents-waits = À sua espera
agents-failed = Falhou
agents-finished = Concluído
agents-new = Nova sessão
agents-new-in = Nova sessão em { $project }
agents-open-project = Abrir um projeto…
agents-choose-project = Escolha a pasta de um projeto
agents-search = Procurar sessões
agents-first = Começar a primeira sessão
agents-more = Mostrar mais
agents-nothing-found = Nada encontrado
agents-nothing-found-detail = Nenhuma sessão tem estas palavras no título.
agents-no-project-open = Abra um projeto
agents-no-project-open-detail = Um projeto é uma pasta em que os agentes trabalham. As sessões dele aparecem aqui.
agents-none-open = Nenhuma sessão aberta
agents-none-open-detail = Escolha uma ou prima { $key } para começar outra.
agents-lost = O serviço dos agentes não responde. Volta a tentar-se.
agents-read-failed = Não foi possível ler as sessões
agents-find-failed = Essa sessão não existe
agents-begin-failed = Não foi possível começar a sessão
agents-no-project = Isto não é uma pasta
agents-open-failed = Não foi possível abrir o projeto
agents-try-again = Tentar de novo
agents-undo = Anular
agents-cancel = Cancelar
agents-close = Fechar
agents-open = Abrir
agents-shortcuts = Atalhos de teclado
agents-keys-sessions = Sessões
agents-keys-window = Janela
agents-next-session = Sessão seguinte
agents-previous-session = Sessão anterior
agents-sidebar-toggle = Mostrar ou ocultar a barra lateral
agents-sidebar-show = Mostrar barra lateral
agents-sidebar-hide = Ocultar barra lateral
agents-sidebar-close = Fechar a barra lateral
agents-sidebar-width = Largura da barra lateral
agents-next-pane = Painel seguinte
agents-copy-code = Copiar código
agents-copy-failed = Não foi possível copiar
agents-earlier = Mostrar anteriores
agents-earlier-failed = Não foi possível ler as mensagens anteriores
agents-thinking = A pensar…
agents-thought = Pensou
agents-thought-for = Pensou durante { $time }
agents-retrying = O modelo não respondeu ({ $why }). Nova tentativa.
agents-folding = A resumir o início da sessão para ganhar espaço
agents-stopped = Parado
agents-stopped-length = A resposta foi cortada aqui: atingiu o comprimento máximo.
agents-stopped-declined = O modelo recusou continuar.
agents-stopped-interrupted = Interrompido aqui porque o serviço terminou.
agents-peer-said = Da sessão “{ $session }”
agents-picture = Imagem
agents-file = Ficheiro { $name }
agents-call-runs = em curso
agents-call-never = não executado
agents-call-denied = recusado
agents-call-cancelled = parado
agents-call-unknown = resultado desconhecido
agents-call-exit = estado de saída { $status }
agents-call-empty = Não há mais nada.
agents-ran-by-user = executado por si
agents-hook-refused = O hook { $hook } recusou: { $text }
agents-hook-halted = O hook { $hook } terminou o trabalho: { $text }
agents-hook-told = O hook { $hook } diz: { $text }
agents-hook-failed = O hook { $hook } falhou: { $text }
agents-conversation = Conversa
agents-rename = Mudar o nome
agents-renamed = Agora chama-se “{ $session }”
agents-delete = Eliminar
agents-deleted = “{ $session }” eliminada
agents-redo = Refazer
agents-undo-failed = Não foi possível anular
agents-change-failed = Não foi possível alterar
agents-keys-write = Escrever
agents-field = Mensagem
agents-send = Enviar
agents-new-line = Nova linha
agents-stop = Parar
agents-stop-failed = Não foi possível parar
agents-send-failed = Isto não foi enviado: { $why }
agents-no-model = Nenhum modelo está configurado. Adicione um fornecedor de IA nas definições.
agents-model = Modelo
agents-queued = Espera até o modelo lá chegar
agents-queued-still = Não foi enviado antes de o serviço terminar
agents-queued-from = De “{ $session }”: { $text }
agents-go-on = Continuar
agents-take-back = Retomar
agents-take-back-failed = Não foi possível retomar isto
agents-add-files = Adicionar ficheiros
agents-remove-file = Remover { $name }
agents-too-many-files = Uma mensagem leva no máximo { $count } ficheiros.
agents-file-unread = Não foi possível ler um ficheiro.
agents-offered = Comandos e ficheiros
agents-offers-failed = Não foi possível ler o que se pode pôr aqui.
agents-to-ask = Ir para o que é perguntado
agents-more-asked = { $count ->
    [one] Depois espera mais uma pergunta
   *[other] Depois esperam mais { $count } perguntas
}
agents-asked-by = O agente “{ $agent }” pergunta isto.
agents-asked-for = Foi a sessão “{ $session }” que quis isto, não o utilizador.
agents-ask-run = Executar este comando?
agents-ask-folder = Na pasta { $folder }
agents-ask-change = Alterar { $path }?
agents-ask-do = Permitir isto?
agents-ask-questions = Algumas perguntas
agents-ask-password = Um programa pede uma palavra-passe
agents-ask-password-about = O que escreve não é mostrado e vai apenas para este programa. O agente nunca o vê.
agents-ask-password-guessed = É uma suposição. Se o programa não pedir uma palavra-passe, o agente pode escrever aqui por si próprio.
agents-no-password = Não é uma palavra-passe
agents-exact = O que faz exatamente
agents-diff-none = O texto fica como está.
agents-diff-large = A alteração é demasiado grande para mostrar aqui: entram { $added } linhas e saem { $removed }.
agents-once = Permitir uma vez
agents-always-project = Sempre para este projeto
agents-always-agent = Sempre para este agente
agents-always-peer = Sempre para esta sessão
agents-always-allows = “{ $button }” permite a partir de agora, sem perguntar:
agents-deny = Recusar
agents-answer-failed = A resposta não chegou
agents-answer = Responder
agents-no-answer = Ignorar
agents-yes = Sim
agents-no = Não
agents-open-page = Abrir { $host }
agents-allowed = O que é sempre permitido…
agents-allowed-in = Sempre permitido em { $project }
agents-allowed-none = Ainda nada. O que permitir sempre para este projeto aparece aqui.
agents-allowed-failed = Não foi possível ler o que é sempre permitido
agents-ask-again = Voltar a perguntar
agents-effort = Esforço
agents-effort-default = Predefinido
agents-effort-default-detail = O que o modelo faz por si
agents-effort-none = Nenhum
agents-effort-none-detail = Responde de imediato, para as coisas mais simples
agents-effort-minimal = Mínimo
agents-effort-minimal-detail = Rápido e barato, para pequenas alterações
agents-effort-low = Baixo
agents-effort-low-detail = Rápido, para tarefas claras
agents-effort-medium = Médio
agents-effort-medium-detail = Demora um pouco, bom para quase tudo
agents-effort-high = Alto
agents-effort-high-detail = Mais lento e mais caro, para problemas difíceis
agents-effort-xhigh = Muito alto
agents-effort-xhigh-detail = Muito mais lento e caro, para trabalhos longos
agents-effort-max = Máximo
agents-effort-max-detail = O mais lento e caro, quando nada mais chega
agents-trash = Eliminadas recentemente
agents-trash-detail = As sessões eliminadas podem ser recuperadas durante { $days } dias. Depois desaparecem de vez.
agents-trash-when = { $project } · eliminada: { $time }
agents-bring-back = Recuperar
agents-brought-back = “{ $session }” recuperada
agents-spent = Contexto e custo
agents-context-full = Contexto a { $percent }%
agents-dollars = { $amount } $
agents-dollars-under = menos de { $amount } $
agents-tokens = { $count } tokens
agents-tokens-of = { $count } de { $most } tokens
agents-context = Contexto
agents-context-detail = O que o modelo lê com cada mensagem. Quando está quase cheio, o início da sessão é resumido.
agents-cost = Custo até agora
agents-cost-detail = Com os agentes que esta sessão iniciou
agents-cost-unknown = Desconhecido
agents-cost-unknown-detail = O lys não conhece o preço de todos os modelos desta sessão. Pode indicá-lo no fornecedor, nas Definições.
agents-cost-flat = Sem custo por token
agents-cost-over = mais de { $cost }
agents-read-new = Lido
agents-read-again = Lido de novo
agents-read-again-detail = O modelo ainda o conhecia, o que custa menos
agents-wrote = Escrito
agents-fold = Resumir agora
agents-fold-failed = Não foi possível resumir a sessão
agents-review = Rever…
agents-review-project = O que o projeto traz…
agents-review-failed = Não foi possível ler o que o projeto traz
agents-brings = Este projeto traz { $what }. Nada disso é usado até confiar no projeto.
agents-brings-changed = Isto mudou desde que confiou no projeto: { $what }.
agents-brings-hooks = { $count ->
    [one] { $count } hook
   *[other] { $count } hooks
}
agents-brings-servers = { $count ->
    [one] { $count } servidor MCP
   *[other] { $count } servidores MCP
}
agents-brings-commands = { $count ->
    [one] { $count } comando
   *[other] { $count } comandos
}
agents-brings-skills = { $count ->
    [one] { $count } habilidade
   *[other] { $count } habilidades
}
agents-brings-agents = { $count ->
    [one] { $count } tipo de agente
   *[other] { $count } tipos de agente
}
agents-brings-hook = Hook { $name }
agents-brings-server = Servidor MCP { $name }
agents-brings-command = Comando { $name }
agents-brings-skill = Habilidade { $name }
agents-brings-agent = Agente { $name }
agents-brings-nothing = Este projeto não traz hooks, servidores MCP nem comandos.
agents-brings-problem = Isto não pode ser usado: { $why }
agents-brings-long = É demasiado longo para mostrar aqui. Abra o ficheiro para o ler.
agents-trust-ask = Confiar em { $project }?
agents-trusted = Confia em { $project }
agents-trust-means = Se confiar, os hooks e os servidores MCP dele são executados com as suas permissões, sem perguntar. O resto é o que é dito aos agentes. Se algo mudar, volta a ser-lhe perguntado. Uma sessão já começada não recebe novos servidores MCP.
agents-trust = Confiar neste projeto
agents-trust-end = Deixar de confiar
agents-trust-not = Não confiar
agents-trusts = Confia em { $project }
agents-trusts-not = Já não confia em { $project }
agents-trust-stale = O projeto mudou desde que o reviu
agents-go-back = Voltar atrás…
agents-go-back-here = Voltar para antes disto…
agents-only-files = Só ficheiros
agents-back-choose = Voltar para antes de que mensagem?
agents-back-earlier = Para mensagens mais antigas, prima primeiro “Mostrar anteriores” por cima da conversa.
agents-back-failed = A sessão não pôde voltar atrás
agents-back-busy = A sessão ou outra deste projeto está a trabalhar
agents-back-both = A conversa e os ficheiros
agents-back-conversation = Só a conversa
agents-back-files = Só os ficheiros
agents-back-ask = Voltar para antes de “{ $text }”?
agents-back-drops = O que foi dito a partir daí desaparece, e a sua mensagem volta ao campo.
agents-back-undo = Pode anular isto.
agents-back-undone = Anular o regresso
agents-back-do = Voltar atrás
agents-went-back = Voltou-se para antes de “{ $text }”
agents-back-created = { $path } volta
agents-back-changed = { $path } volta ao que era
agents-back-deleted = { $path } é eliminado
agents-back-by-other = { $change }, não por esta sessão
agents-back-not-kept = Os ficheiros não foram guardados nessa altura, por isso só a conversa volta atrás.
agents-back-same = Os ficheiros do projeto estão como estavam então.
agents-back-count = { $count ->
    [one] Muda { $count } ficheiro do projeto:
   *[other] Mudam { $count } ficheiros do projeto:
}
agents-back-others = { $count ->
    [one] { $count } deles foi escrito por último por si ou por outro programa, não por esta sessão.
   *[other] { $count } deles foram escritos por último por si ou por outro programa, não por esta sessão.
}
agents-back-more = e mais { $count }
agents-back-stays = Isto não pode ser desfeito: o que os comandos fizeram, os ficheiros fora do projeto e os que o git ignora.
agents-back-left = { $count ->
    [one] { $count } ficheiro foi escrito entretanto e fica como está: { $files }
   *[other] { $count } ficheiros foram escritos entretanto e ficam como estão: { $files }
}
agents-editor = Escrever no seu editor
agents-editor-none = Defina $VISUAL ou $EDITOR para escrever num editor
agents-editor-failed = Não foi possível obter o texto do seu editor
agents-find = Procurar na conversa
agents-find-nth = { $nth } de { $count }
agents-find-before = Anterior
agents-find-after = Posterior
agents-more-actions = Mais ações
agents-add = Adicionar ficheiros, comandos e mais
agents-add-mention = Mencionar um ficheiro do projeto
agents-add-command = Executar um comando
agents-changes = Alterações
agents-approvals = Quando pergunta
agents-approvals-rules = Perguntar antes
agents-approvals-rules-detail = Pergunta antes dos comandos e das alterações indicadas nas suas regras
agents-approvals-all = Nunca perguntar
agents-approvals-all-detail = Executa e altera tudo sem perguntar, exceto o que as suas regras negam
agents-tokens-thousands = { $count } mil tokens
agents-did-run =
    { $count ->
        [one] um comando executado
       *[other] { $count } comandos executados
    }
agents-did-read =
    { $count ->
        [one] um ficheiro lido
       *[other] { $count } ficheiros lidos
    }
agents-did-search =
    { $count ->
        [one] uma busca
       *[other] { $count } buscas
    }
agents-did-edit =
    { $count ->
        [one] um ficheiro editado
       *[other] { $count } ficheiros editados
    }
agents-did-fetch =
    { $count ->
        [one] uma página aberta
       *[other] { $count } páginas abertas
    }
agents-did-other =
    { $count ->
        [one] um passo
       *[other] { $count } passos
    }
agents-field-new = Peça uma alteração em { $project } ou faça uma pergunta
agents-field-goes-on = Responder…
agents-new-ask = O que fazemos em { $project }?
agents-new-project = Projeto: { $project }
agents-recent = Recentes
agents-folded = { $count ->
    [one] { $count } sessão
   *[other] { $count } sessões
}
agents-fold-project = Recolher ou expandir o projeto
agents-copy = Copiar
agents-copy-message = Copiar a mensagem
agents-open-picture = Abrir a imagem
agents-open-picture-failed = Não foi possível abrir a imagem
agents-always-what = O que permite “{ $button }”?
agents-approvals-edits = Editar livremente
agents-approvals-edits-detail = Nunca pergunta antes de alterar ficheiros do projeto; antes dos comandos, sim
agents-never-ask = Nunca perguntar nesta sessão?
agents-never-ask-means = Os agentes em { $project } poderão executar qualquer comando e alterar qualquer ficheiro que o utilizador possa alterar, sem perguntar.
agents-never-ask-ends = O que as suas regras negam continua negado. Vale apenas para esta sessão.
agents-place = Onde trabalha
agents-place-project = Em { $project }
agents-place-project-detail = Altera diretamente os seus ficheiros
agents-place-copy = Numa cópia
agents-place-copy-detail = Os seus ficheiros ficam como estão até trazer as alterações
agents-place-from = Com que começa a cópia
agents-place-now = Como está agora
agents-place-now-on = { $branch }, como está agora
agents-place-now-detail = Com o que ainda não está num commit
agents-copy-on = Trabalha numa cópia, em { $branch }
agents-copy-bring = Trazer as alterações
agents-copy-open = Abrir a pasta
agents-copy-drop = Deitar fora a cópia…
agents-copy-keep = Mantê-la
agents-copy-brought = { $count ->
    [one] { $count } ficheiro trazido para { $project }
   *[other] { $count } ficheiros trazidos para { $project }
}
agents-copy-nothing = { $project } já tem tudo
agents-copy-clashes = Nada foi trazido
agents-copy-clashes-means = Estes ficheiros mudaram na cópia e em { $project }, nos mesmos sítios. Peça que sejam unidos na cópia ou altere-os:
agents-copy-bring-failed = Não foi possível trazer as alterações
agents-copy-busy = A sessão está a trabalhar
agents-copy-look-failed = Não foi possível ler a cópia
agents-copy-stale = A cópia mudou desde que a reviu
agents-copy-drop-failed = Não foi possível deitar fora a cópia
agents-copy-dropped = A cópia já não existe, e a sessão continua em { $project }
agents-copy-drop-ask = Deitar fora a cópia?
agents-copy-files = { $count ->
    [one] { $count } ficheiro alterado está só na cópia:
   *[other] { $count } ficheiros alterados estão só na cópia:
}
agents-copy-commits = { $count ->
    [one] { $count } commit está só na cópia:
   *[other] { $count } commits estão só na cópia:
}
agents-copy-ignored = Os ficheiros que o git ignora também desaparecem:
agents-copy-drop-means = Isto não pode ser anulado. A conversa fica.
agents-copy-drop-do = Deitar fora
agents-clear = Limpar
agents-choose = Escolher
agents-copied = Copiado
agents-scroll = Percorrer
agents-models-failed = Não foi possível carregar os modelos
agents-question-of = Pergunta { $nth } de { $count }
agents-goal = Objetivo…
agents-goal-clear = Retirar o objetivo
agents-goal-ask = O que deve esta sessão alcançar?
agents-goal-means = O agente trabalha até isto ser alcançado. Sempre que termina, um modelo verifica o objetivo, até { $count } vezes depois da sua última mensagem, e diz o que falta.
agents-goal-set = Definir o objetivo
agents-goal-not-set = Não foi possível definir o objetivo
agents-goal-not-cleared = Não foi possível retirar o objetivo
agents-goal-line = Objetivo: { $goal }
agents-goal-open = Ainda não alcançado
agents-goal-met = Alcançado
agents-goal-asks = Parado: precisa de si
agents-goal-cancelled = Parado por si
agents-goal-failed = Parado por um erro
agents-goal-spent = Parado: ainda não alcançado
agents-goal-unjudged = Parado: não foi possível verificar o objetivo
agents-goal-resumes = Com a sua próxima mensagem continua.
agents-goal-rounds = { $count ->
    [one] verificado uma vez
   *[other] verificado { $count } vezes
}
agents-judging = A verificar o objetivo
