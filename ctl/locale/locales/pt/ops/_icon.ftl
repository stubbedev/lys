### lysctl icon

icon-summary = Os ícones da barra e dos menus
icon-service = os ícones
icon-installed = instalado
icon-import-by-hand = importe-o à mão
icon-removed = removidos
icon-opened = aberta
icon-copied = { $count ->
    [one] ícone em { $directory }
   *[other] ícones em { $directory }
}
icon-every-icon-there = Todos os ícones que a configuração indica estão instalados.
icon-label-set = Conjunto
icon-label-result = Resultado
icon-label-prefix = Prefixo
icon-label-has = O que tem
icon-label-site = Os seus ícones
icon-label-installed-by = Instalado com
icon-error-none-installed = nenhum ícone foi instalado: { $failures }
icon-error-name-required = { $path } é um único ficheiro, cujo ícone precisa de um nome

## list
icon-list = Listar os ícones instalados
icon-list-help = Os ícones que correspondem a QUERY vêm da melhor correspondência para a pior.
icon-list-query = Apenas aqueles cujo nome corresponde a isto, como no lançador
icon-list-set = Apenas os deste conjunto
icon-list-example-1 = encontrar um ícone para desligar coisas
icon-list-example-2 = listar os ícones importados
icon-list-empty = Não há ícones assim instalados.

## install
icon-install = Transferir ícones de um conjunto
icon-install-help = icon sets lista os conjuntos, com os sites que mostram os seus ícones.
icon-install-set = O conjunto de onde os transferir
icon-install-slug = O nome que o conjunto dá ao ícone
icon-install-example-1 = instalar tb-home-symbolic e tb-settings-symbolic

## import
icon-import = Instalar ícones a partir dos seus próprios ficheiros SVG
icon-import-help = Um ícone chama-se cm-NAME-symbolic. Os de uma pasta recebem o nome dos seus ficheiros e mantêm o prefixo de um conjunto.
icon-import-path = O ficheiro SVG ou uma pasta com eles
icon-import-name = Como chamar o ícone de um único ficheiro
icon-import-example-1 = instalar cm-logo-symbolic
icon-import-example-2 = instalar todos os ícones de uma pasta
icon-import-empty = Não contém ficheiros SVG.

## remove
icon-remove = Remover ícones instalados
icon-remove-help = Apenas os da sua própria pasta: o que o lys traz fica.
icon-remove-name = O ícone, tal como list o mostra
icon-remove-confirm = Remover { $icons }?

## export
icon-export = Copiar todos os ícones instalados para uma pasta
icon-export-help = Noutro computador, icon import vai buscá-los lá.
icon-export-directory = Para onde os copiar; é criada se não existir

## setup
icon-setup = Instalar os ícones que o lys traz

## sets
icon-sets = Listar os conjuntos de ícones de onde instalar
icon-sets-empty = Não há conjuntos de ícones.

## missing
icon-missing = Listar os ícones que a configuração indica e que ninguém instalou

## sync
icon-sync = Instalar os ícones que a configuração indica e que ninguém instalou
icon-sync-help = Para uma configuração partilhada entre vários computadores. Os ícones importados não se podem transferir de lado nenhum; são indicados.

## open
icon-open = Abrir a pasta dos seus ícones no gestor de ficheiros
