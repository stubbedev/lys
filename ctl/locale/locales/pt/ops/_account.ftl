### lysctl account

account-summary = As contas do correio, dos calendários e dos contactos
account-service = o serviço de contas
account-label-provider = Fornecedor
account-label-services = Usada para
account-label-imap = Servidor de entrada
account-label-smtp = Servidor de saída
account-label-caldav = Calendários
account-label-carddav = Contactos
account-label-synced = Última sincronização
account-label-client = Id de cliente
account-label-guide = Guia
account-param-service = O serviço
account-param-password = A palavra-passe da conta
account-empty = Nenhuma conta está configurada.

## list
account-list = Listar as contas e o estado dos seus serviços

## show
account-show = Mostrar uma conta com os seus servidores

## add
account-add = Adicionar uma conta pelo seu endereço
account-add-help = Os seus servidores são procurados, e só é preciso indicar os que não forem encontrados. Uma conta da Google ou do Microsoft 365 não precisa de palavra-passe: inicie sessão depois com sign-in.
account-add-example = configurar correio e calendários e pedir a palavra-passe
account-add-address = O endereço de correio
account-add-name = Como chamar a conta, o seu endereço se não for indicado
account-add-person = O seu nome, como os destinatários o veem
account-add-service = Para que serve a conta, tantas vezes quantas forem precisas; correio se não for indicado
account-add-mail-server = O servidor { $protocol }, como ANFITRIÃO ou ANFITRIÃO:PORTA; a porta do STARTTLS escolhe-o
account-add-dav-server = O endereço https do servidor { $protocol }
account-add-username = O nome de utilizador nos servidores, o endereço se não for indicado
account-added = adicionada
account-added-sign-in = adicionada; sign-in inicia a sessão
account-error-no-server = não foi encontrado nenhum servidor { $protocol } para { $address }; indique-o com { $flag }
account-error-no-password = esta conta precisa da palavra-passe: { $flag }
account-error-bad-server = { $value } não é ANFITRIÃO nem ANFITRIÃO:PORTA
account-error-bad-name = { $name } não tem letras de a a z nem algarismos
account-error-taken = já existe uma conta com o id { $name }

## remove
account-remove = Esquecer uma conta com as suas palavras-passe e a sua sessão
account-remove-confirm = Esquecer a conta { $name } com as suas palavras-passe?
account-removed = esquecida

## use
account-use = Ligar ou desligar um serviço de uma conta
account-use-help = Um servidor em falta é procurado. Se a sessão ainda não permitir o serviço, o próximo sign-in pede-o.
account-use-state = Se a conta é usada para isso

## password
account-password = Alterar a palavra-passe de uma conta
account-password-service = Só para este serviço, que fica com uma palavra-passe própria
account-password-kept = palavra-passe guardada

## sign-in
account-sign-in = Começar a iniciar sessão numa conta num navegador
account-sign-in-help = Mostra o endereço da página onde iniciar sessão. Os serviços da conta ligam-se quando isso estiver feito lá; list mostra o seu estado.

## sync
account-sync = Sincronizar uma conta agora
account-sync-help = Regressa assim que os serviços da conta começam a procurar, não quando terminam; list mostra o seu estado.
account-syncing = a procurar alterações

## clients
account-clients = Listar os clientes OAuth com que as contas iniciam sessão
account-clients-empty = Em nenhum fornecedor se inicia sessão assim.

## set-client
account-set-client = Definir o cliente OAuth de um fornecedor
account-set-client-help = O lys não tem um cliente próprio. clients mostra o guia para obter um.
account-set-client-provider = O fornecedor, como clients o mostra
account-set-client-id = O id de cliente
account-set-client-secret = O segredo do cliente, se o fornecedor der um

## watch
account-watch = Mostrar as contas e o seu estado, agora e quando mudam
