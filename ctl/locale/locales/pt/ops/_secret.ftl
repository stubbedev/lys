### lysctl secret

secret-summary = As palavras-passe e chaves do porta-chaves
secret-service = o porta-chaves
secret-locked = bloqueado
secret-unlocked = desbloqueado
secret-kept = guardado
secret-deleted = eliminado
secret-label-label = Etiqueta
secret-label-attributes = Atributos
secret-label-secrets = Segredos
secret-param-item = A etiqueta ou o caminho de um segredo, tal como list os mostra
secret-error-no-collection = nenhuma coleção se chama { $name }
secret-error-no-secret = nenhum segredo se chama { $name }
secret-error-several-secrets =
    { $count ->
       *[other] { $count } segredos chamam-se { $name }; indique um deles pelo caminho
    }
secret-error-not-text = o segredo não é texto, e JSON só pode conter texto
secret-error-not-attribute = { $name } não tem a forma NAME=VALUE
secret-error-not-path = { $name } não é um caminho do porta-chaves
secret-error-empty-label = a etiqueta está vazia

## list
secret-list = Listar os segredos, sem o que contêm
secret-list-help = Dos segredos de uma coleção bloqueada vê-se apenas o caminho.
secret-list-query = Apenas aqueles cuja etiqueta, caminho ou atributos contêm isto
secret-list-collection = Apenas os de uma coleção, indicada pela etiqueta ou pelo caminho
secret-list-empty = Não foram encontrados segredos nas coleções desbloqueadas.

## get
secret-get = Mostrar o que um segredo contém
secret-get-help = Um porta-chaves bloqueado é primeiro desbloqueado, o que pede a sua palavra-passe.

## set
secret-set = Guardar um segredo no porta-chaves
secret-set-help = Um segredo com os mesmos atributos é substituído. Sem atributos, é a etiqueta que distingue os segredos.
secret-set-label = Como chamar o segredo
secret-set-value = O que contém
secret-set-attribute = Um NAME=VALUE pelo qual o encontrar, tantas vezes quantas forem precisas
secret-set-example-1 = pedir a palavra-passe e guardá-la
secret-set-example-2 = guardá-lo onde os programas procuram esse atributo

## remove
secret-remove = Eliminar um segredo do porta-chaves
secret-remove-confirm = Eliminar definitivamente o segredo { $name }?

## collections
secret-collections = Listar as coleções que contêm os segredos
secret-collections-empty = Não há coleções.
