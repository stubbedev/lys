### lysctl login

login-summary = O ecrã de início de sessão, e a mudança para outro utilizador
login-service-display-manager = o gestor de ecrã
login-service-lock-screen = o ecrã de bloqueio
login-error-run = executar { $program } { $mode }

## switch-user
login-switch-user = Bloquear as sessões em execução e mostrar o ecrã de início de sessão para outro utilizador
login-switch-user-help = Só o root e os utilizadores com uma sessão iniciada a partir do ecrã de início de sessão o podem fazer.

## apply-config
login-apply-config = Aplicar ao ecrã de início de sessão as definições de início de sessão de um ficheiro
login-apply-config-help = O ficheiro contém uma tabela login, ou as suas chaves no nível superior. A resposta indica o ficheiro onde a alteração foi escrita. Sem uma sessão iniciada a partir do ecrã de início de sessão, o polkit pede um administrador. Onde o greetd gere o ecrã de início de sessão, o root altera-o com { $program } apply-config.
login-apply-config-file = O ficheiro YAML
login-apply-config-example-1 = mostrar o que greeter.yaml define no próximo ecrã de início de sessão

## record-cursor
login-record-cursor = Fazer o próximo ecrã de início de sessão mostrar o cursor desta sessão
login-record-cursor-help = Lê XCURSOR_THEME, e XCURSOR_SIZE ou HYPRCURSOR_SIZE. O { $shell } fá-lo ao arrancar.
login-record-cursor-none = A sessão não indica nenhum cursor, por isso nada foi guardado

## check-pam
login-check-pam = Verificar se o ecrã de bloqueio o consegue desbloquear através de um serviço PAM
login-check-pam-help = Não pede nenhuma palavra-passe nem conta nenhuma tentativa falhada. Falha com o motivo quando o serviço não consegue.
login-check-pam-service = O serviço PAM
login-check-pam-example-1 = verificar o serviço antes de login.lock.pam-service o indicar
