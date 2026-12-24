### Portal Dialogs

portal-unnamed-app = Uma aplicação
portal-allow = Permitir
portal-allow-once = Permitir uma vez
portal-allow-chat = Sempre nesta conversa
portal-tool-title = Permitir { $tool }?
portal-permission = Permissão
portal-deny = Negar
portal-cancel = Cancelar

## Authentication
portal-auth-title = Autenticação necessária
portal-auth-submit = Autenticar
portal-auth-detail = { $label }: { $value }

## Account information
portal-account-title = Partilhar as informações da conta?
portal-account-reason = Uma aplicação pede o seu nome e avatar.
portal-account-share = Partilhar
portal-account-choose-picture = Escolher imagem…
portal-account-remove-picture = Remover imagem

## Passwords
portal-password = Palavra-passe
portal-password-repeat = Repita a palavra-passe
portal-password-wrong = A palavra-passe está incorreta. Tente novamente.
portal-password-empty = Introduza uma palavra-passe.
portal-password-mismatch = As palavras-passe não coincidem.
portal-password-unlock = Desbloquear
portal-password-continue = Continuar

## Wallpaper
portal-wallpaper-title = Definir como fundo do ecrã?
portal-wallpaper-set = Definir fundo

## USB devices
portal-usb-title = Permitir o acesso a dispositivos USB?
portal-usb-body = A aplicação pode usar os dispositivos que deixar assinalados até revogar o acesso.
portal-usb-read-only = { $device } — só leitura
portal-usb-read-write = { $device } — leitura e escrita

## Launchers
portal-install-title = Instalar «{ $name }»?
portal-install-title-unnamed = Instalar o lançador?
portal-install-target = Abre { $address }
portal-install = Instalar

## Applications
portal-open-title = Abrir com
portal-open-target = Escolha uma aplicação para abrir «{ $target }».
portal-open-search = Procurar aplicações…
portal-open-always = Usar sempre para este tipo de ficheiro
portal-open = Abrir

## Global shortcuts
portal-shortcuts-title = Atalhos globais
portal-shortcuts-allow = Permitir atalhos globais?
portal-shortcuts-in-background = Funcionam enquanto a aplicação está em segundo plano.
portal-shortcuts-unidentified = Não foi possível identificar esta aplicação, por isso só duram até ela fechar esta sessão.
portal-shortcuts-none = Esta aplicação não tem atalhos atribuídos.
portal-shortcuts-config-keys = As teclas definem-se nos atalhos do seu compositor.
portal-shortcuts-config-bind = Atribua no seu compositor
portal-shortcuts-line = • { $shortcut }: { $keys }
portal-shortcuts-used-here = { $shortcut } já usa { $keys }
portal-shortcuts-used = Outro atalho já usa { $keys }.
portal-shortcuts-refused = { $keys } não pode ser um atalho global.
portal-shortcuts-unknown-key = { $keys } não é uma tecla válida para um atalho.
portal-shortcuts-save = Guardar
portal-shortcuts-done = Concluído
portal-shortcuts-close = Fechar

## Remote control and input capture
portal-device-keyboard = o seu teclado
portal-device-pointer = o seu ponteiro
portal-device-touchscreen = o seu ecrã tátil
# { $items } are one or more phrases with commas between them, { $last } the last one
portal-phrases = { $items } e { $last }
portal-remote-title = Permitir o controlo remoto?
# { $asks } lists the next three
portal-remote-asks = Pede para { $asks }.
portal-remote-control = controlar { $devices }
portal-remote-screen = ver o seu ecrã
portal-remote-clipboard = usar a sua área de transferência
portal-remote-nothing = Pede uma sessão de ambiente de trabalho remoto sem dispositivos.
portal-capture-title = Permitir a captura da entrada?
portal-capture-body = Pede para tomar { $devices } quando o ponteiro ultrapassar uma margem do ecrã, para controlar outro computador. Super+Escape devolve-lhe o controlo.

## Screenshot
portal-screenshot-title = Tirar uma captura de ecrã
portal-screenshot-subtitle = Escolha o que capturar.
portal-screenshot-take = Capturar
portal-screenshot-grab = Capturar
portal-screenshot-screen = Ecrã inteiro
portal-screenshot-window = Uma janela
portal-screenshot-area = Uma área
portal-screenshot-pointer = Mostrar o ponteiro

## Virtual display
portal-virtual-title = Adicionar um ecrã virtual?
portal-virtual-body = Quer adicionar um ecrã virtual: o seu ambiente de trabalho estende-se para um novo ecrã que só ela mostra, e podem mover-se janelas para lá.
portal-virtual-add = Adicionar ecrã

## The app’s key in the vault
portal-secret-title = Guardar a chave desta aplicação no Bitwarden?
portal-secret-body = A chave cifra as palavras-passe que esta aplicação guarda. No seu cofre Bitwarden sobrevive a uma reinstalação e é a mesma em todos os computadores onde usar o cofre. Em qualquer caso, fica uma cópia no porta-chaves deste computador.
portal-secret-keep = Guardar no cofre
portal-secret-local = Só neste computador

## Background
portal-background-title = { $app } está a ser executado em segundo plano
portal-background-body = Não tem nenhuma janela aberta. Permitir que continue em execução?
portal-background-forbid = Proibir

## Reminder of a shared screen
portal-reminder-title = { $app } pode partilhar o seu ecrã sem perguntar
portal-reminder-body = { $days ->
    [one] Permitiu-o há um dia. Continuar a permitir?
   *[other] Permitiu-o há { $days } dias. Continuar a permitir?
}
portal-reminder-keep = Manter
portal-reminder-revoke = Revogar
portal-reminder-settings = Abrir definições

## Inhibitors
portal-inhibit-reason = Pedido pela aplicação
