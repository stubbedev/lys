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
