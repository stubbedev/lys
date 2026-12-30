settings-login-background-mode = Fundo
    .description = Como o fundo do ecrã de início de sessão é desenhado: cor sólida, uma imagem ou a imagem de fundo

settings-login-background-image = Imagem de fundo
    .description = Imagem mostrada atrás do ecrã de início de sessão quando o fundo é Imagem

settings-login-background-color = Cor de fundo
    .description = Cor de preenchimento atrás do ecrã de início de sessão quando o fundo é Cor

settings-login-blur = Desfoque
    .description = Quanto um fundo de imagem ou imagem de fundo é desfocado; 0 mantém-no nítido

settings-login-show-clock = Mostrar relógio
    .description = Mostrar um relógio acima do pedido de credenciais

settings-login-clock-format = Formato do relógio
    .description = Como a hora aparece no ecrã de início de sessão

settings-login-date-format = Formato da data
    .description = Como a data aparece no ecrã de início de sessão

settings-login-max-attempts = Máximo de tentativas
    .description = Palavras-passe erradas no ecrã de bloqueio antes de a escrita ser bloqueada, com o ecrã ainda bloqueado; 0 não define limite

settings-login-show-failed-attempts = Mostrar tentativas falhadas
    .description = Mostrar o número de tentativas falhadas no ecrã de bloqueio

settings-login-lock-enabled = Ativado
    .description = Permitir que o lys-shell bloqueie a sessão (responde a loginctl lock-session e lysctl session lock)

settings-login-lock-external-confirms = Outro bloqueador confirma o bloqueio
    .description = O bloqueador usado em alternativa avisa o logind quando tiver bloqueado, e a suspensão espera por ele, cinco segundos no máximo. Deixe desligado se ele não avisar, ou cada suspensão espera esse tempo

settings-login-lock-lock-on-start = Bloquear ao iniciar
    .description = Bloquear a sessão logo que a shell inicia, para configurações de início de sessão automático em que o ecrã de bloqueio é a barreira de acesso

settings-login-lock-grace-period-ms = Período de tolerância
    .description = Durante quanto tempo após o bloqueio o ecrã ainda se desbloqueia sem palavra-passe

settings-login-lock-blank-timeout-ms = Tempo até escurecer
    .description = Escurecer o ecrã de bloqueio após este tempo sem uso; quando os ecrãs se desligam define-se na página Inatividade e energia

settings-login-lock-pam-service = Serviço PAM
    .description = Serviço PAM que verifica a palavra-passe, como system-auth ou login

settings-login-lock-show-media = Mostrar o que está a tocar
    .description = Mostrar a faixa em reprodução com reproduzir/pausa e seguinte no ecrã de bloqueio (apenas capas locais)

settings-login-lock-show-battery = Mostrar bateria
    .description = Mostrar a carga da bateria no ecrã de bloqueio; ausente sem bateria

settings-login-lock-fingerprint = Impressão digital
    .description = Desbloquear com uma impressão digital registada (fprintd) além da palavra-passe

settings-login-lock-show-switch-user = Mostrar Mudar de utilizador
    .description = Oferecer "Mudar de utilizador" no ecrã de bloqueio quando a máquina tem mais de uma conta
settings-login-lock-next-event = Próximo evento
    .description = O que o ecrã de bloqueio diz do próximo evento no dia em que acontece. Qualquer pessoa que passe pelo seu ecrã pode lê-lo; um evento privado nunca mostra o título

settings-login-greeter-show-user-list = Mostrar lista de utilizadores
    .description = Mostrar avatares clicáveis dos utilizadores da máquina acima do campo do nome de utilizador

settings-login-greeter-show-power-buttons = Mostrar botões de energia
    .description = Mostrar os botões de encerrar/reiniciar no fundo do ecrã de início de sessão

settings-login-greeter-fingerprint = Início de sessão por impressão digital
    .description = Iniciar sessão com uma impressão digital registada (fprintd) além da palavra-passe

settings-login-greeter-match-cursor = Usar o meu cursor
    .description = Mostrar o cursor da última sessão iniciada em vez do tema e do tamanho definidos aqui

settings-login-greeter-cursor-theme = Tema do cursor
    .description = Tema do cursor no ecrã de início de sessão; sem definir, o do sistema

settings-login-greeter-cursor-size = Tamanho do cursor
    .description = Tamanho lógico do cursor; escalado por ecrã para que as saídas HiDPI tenham um cursor nítido

settings-login-greeter-screen-reader = Leitor de ecrã
    .description = Leitor de ecrã que o menu de acessibilidade do ecrã de início de sessão e Super+Alt+S iniciam; oculto quando não está instalado

enum-lock-event-nothing = Nada
enum-lock-event-time = Só a hora
enum-lock-event-time-and-title = Hora e título
enum-lock-background-color = Cor
enum-lock-background-image = Imagem
enum-lock-background-wallpaper = Imagem de fundo
