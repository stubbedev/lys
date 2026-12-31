### lysctl contact

contact-summary = Os contactos e os seus livros de endereços
contact-service = o serviço de contactos
contact-param-contact = O nome, um endereço ou o id de um contacto
contact-label-name = Nome
contact-label-email = Correio
contact-label-phone = Telefone
contact-label-organization = Organização
contact-label-title = Cargo
contact-label-link = Ligação
contact-label-address = Morada
contact-label-birthday = Aniversário
contact-label-note = Nota
contact-label-date = Data
contact-label-occasion = Ocasião
contact-label-years = Anos
contact-label-book = Livro
contact-label-from = Guardado em
contact-error-none-called = nenhum contacto se chama { $name }
contact-error-several-called =
    { $count ->
       *[other] { $count } contactos chamam-se { $name }; indique um por um endereço ou pelo id
    }
contact-error-no-book = nenhum livro de endereços se chama { $name }
contact-error-several-books =
    { $count ->
       *[other] { $count } livros de endereços chamam-se { $name }; indique um pelo id
    }
contact-error-no-usual = não há livro de endereços para um contacto novo; indique um
contact-error-not-day = { $value } não é um dia como 1990-03-31, ou --03-31 sem o ano

## list
contact-list = Listar os contactos
contact-list-help = Os cartões da mesma pessoa em vários livros são um só contacto.
contact-list-empty = Não há contactos.

## search
contact-search = Encontrar contactos por tudo o que os seus cartões dizem
contact-search-help = As palavras encontram-se pelo começo, também as iniciais e partes de um número, sem acentos. Primeiro vêm aqueles a quem mais se escreve.
contact-search-words = As palavras a procurar
contact-search-empty = Nenhum contacto tem estas palavras.

## show
contact-show = Mostrar um contacto por inteiro

## birthdays
contact-birthdays = Listar os aniversários, primeiro o próximo
contact-birthdays-empty = Nenhum contacto tem aniversário.

## new
contact-create = Adicionar um contacto
contact-create-example = adicionar um contacto com um endereço e um aniversário
contact-create-name = Como se chama o contacto
contact-create-email = Um endereço para onde escrever; pode repetir-se
contact-create-phone = Um número para onde ligar; pode repetir-se
contact-create-organization = Onde trabalha o contacto
contact-create-birthday = O aniversário, como 1990-03-31, ou --03-31 sem o ano
contact-create-note = Uma nota sobre o contacto
contact-create-book = O livro onde adicionar, o habitual se não for indicado

## edit
contact-edit = Alterar um contacto
contact-edit-help = Só muda o que for indicado. Os endereços ou números indicados passam a ser todos os que há.
contact-edit-example-1 = alterar onde trabalha um contacto, e esquecer o aniversário
contact-edit-example-2 = acrescentar um endereço ao que já há
contact-edit-book = O livro para onde mover o contacto
contact-error-several-cards =
    { $count ->
       *[other] o contacto tem { $count } cartões, e só um pode ser movido de cada vez: mova-o na janela Contactos
    }

## delete
contact-delete = Eliminar um contacto
contact-delete-help = Todos os cartões do contacto são eliminados, também no servidor de uma conta.
contact-delete-confirm = Eliminar { $name }?
contact-deleted = Eliminado

## import
contact-import = Adicionar os contactos de um ficheiro .vcf
contact-import-help = O que já existe fica como o ficheiro o tem.
contact-import-file = O ficheiro .vcf
contact-imported =
    { $count ->
        [one] { $count } contacto adicionado
       *[other] { $count } contactos adicionados
    }

## export
contact-export = Escrever contactos num ficheiro .vcf
contact-export-file = O ficheiro a escrever
contact-export-contacts = Os contactos a escrever, todos se não forem indicados
contact-exported =
    { $count ->
        [one] { $count } contacto escrito
       *[other] { $count } contactos escritos
    }

## books
contact-books = Listar os livros de endereços
contact-books-help = Um livro é guardado só pelo lys-contacts, numa pasta de ficheiros .vcf ou no servidor de uma conta.

## sync
contact-sync = Sincronizar agora os livros de endereços

## watch
contact-watch = Mostrar os contactos, agora e quando mudam
