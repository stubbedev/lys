### lysctl agent

agent-service = les agents de programmation
agent-summary = Les sessions des agents de programmation et leurs modèles
agent-param-session = L’identifiant d’une session, ou son début
agent-unknown = inconnu
agent-label-session = Session
agent-label-title = Titre
agent-label-project = Projet
agent-label-model = Modèle
agent-label-changed = Modifiée
agent-label-cost = Coût
agent-label-window = Contexte
agent-label-output = Réponse la plus longue
agent-label-reads = Un million lus
agent-label-writes = Un million écrits
agent-by-user = Vous
agent-by-agent = Agent
agent-by-session = Une autre session
agent-empty = Il n’y a aucune session.
agent-models-empty = Il n’y a aucun modèle. Ajoutez un fournisseur dans les réglages.
agent-error-limit = il ne peut pas y en avoir moins que zéro
agent-error-none-deleted = aucune session supprimée n’a l’identifiant { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } sessions supprimées ont un identifiant qui commence par { $name }
    }

## run
agent-run = Interroger un agent et afficher ce qu’il répond
agent-run-help = Il travaille dans le projet d’un dossier, dans une nouvelle session si aucune n’est nommée. Un appel qui demande une approbation est refusé dans une nouvelle session, car personne n’est là pour répondre. Ce que font les outils est dit sur la sortie d’erreur. Ctrl+C l’arrête.
agent-run-prompt = Que demander
agent-run-input = Ce qui l’accompagne, comme un diff
agent-run-project = Le dossier où travailler, le dossier actuel par défaut
agent-run-session = L’identifiant d’une session à poursuivre, ou son début
agent-run-model = Le modèle à interroger, sous la forme fournisseur/modèle
agent-run-small-model = Le modèle qui écrit les titres et les résumés, sous la forme fournisseur/modèle
agent-run-effort = Combien le modèle réfléchit
agent-run-quiet = N’afficher que la dernière réponse
agent-run-approve-all = Autoriser chaque appel d’outil sans demander, quoi que disent les réglages ; ce que vos règles refusent reste refusé
agent-run-example-1 = Poser une question sur le projet de ce dossier
agent-run-example-2 = Faire écrire un message sur ce que git diff affiche, reçu par un tube
agent-run-waits = attend une approbation : { $action }
agent-error-model = { $value } n’est pas un modèle : écrivez-le fournisseur/modèle
agent-error-no-prompt = il n’y a aucune demande
agent-error-session-project = une session a déjà un projet, un autre ne peut donc pas être indiqué

## list
agent-list = Lister les sessions, la dernière modifiée en premier
agent-list-project = Le dossier du seul projet à lister
agent-list-limit = Combien en lister au plus

## show
agent-show = Afficher ce qui a été dit dans une session

## rename
agent-rename = Donner un autre titre à une session
agent-rename-title = Le titre qu’elle aura

## stop
agent-stop = Arrêter ce que fait une session
agent-stop-help = Les demandes qui y attendent sont abandonnées.

## delete
agent-delete = Supprimer une session
agent-delete-help = lysctl agent restore la récupère pendant 30 jours.

## restore
agent-restore = Récupérer une session supprimée

## models
agent-models = Lister les modèles qu’une session peut utiliser
agent-models-help = Le coût d’un modèle est donné pour un million de jetons, en dollars américains.

## watch
agent-watch = Afficher les sessions, maintenant et quand elles changent
