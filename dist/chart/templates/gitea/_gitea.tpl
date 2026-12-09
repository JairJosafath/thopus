{{/*
Gitea, the seed and the CI runners. Hand-written: the helm plugin generates only
from dist/install.yaml, and the Kind test environment installs these from
config/gitea, hack/seed and config/runner instead. A change to Gitea's settings
belongs in both config/gitea and here.
*/}}
{{- define "thopus.giteaNamespace" -}}
{{- .Values.gitea.namespace | default .Release.Namespace }}
{{- end }}

{{/* Gitea's in-cluster URL, without a trailing slash. */}}
{{- define "thopus.giteaURL" -}}
{{- printf "http://gitea.%s.svc.cluster.local:3000" (include "thopus.giteaNamespace" .) }}
{{- end }}

{{/*
gitea.externalURL without a trailing slash, or nothing: refused unless it is
http(s)://host[:port] with no path, user, query or fragment (#121). Gitea
serves a sub-path too, but the registry's names and the UI's links assume the
root.
*/}}
{{- define "thopus.giteaExternalURL" -}}
{{- with .Values.gitea.externalURL }}
{{- $url := . | trimSuffix "/" }}
{{- if not (regexMatch "^https?://[a-zA-Z0-9.-]+(:[0-9]+)?$" $url) }}
{{- fail (printf "gitea.externalURL %q must be http(s)://host[:port], with no path, user, query or fragment" .) }}
{{- end }}
{{- $url }}
{{- end }}
{{- end }}

{{/* gitea.externalURL's host[:port], or nothing. */}}
{{- define "thopus.giteaExternalHost" -}}
{{- with include "thopus.giteaExternalURL" . }}
{{- regexReplaceAll "^https?://" . "" }}
{{- end }}
{{- end }}

{{/*
gitea.externalURL as a GitProvider's ci.giteaActions.publicURL: https on 443
only, which is all a remote test environment's machine reaches; otherwise
nothing, and remote CI stays off.
*/}}
{{- define "thopus.giteaPublicURL" -}}
{{- $url := include "thopus.giteaExternalURL" . }}
{{- if regexMatch "^https://[^/:]+(:443)?$" $url }}
{{- $url }}
{{- end }}
{{- end }}

{{/* Gitea's ROOT_URL, without a trailing slash: the external URL, else the in-cluster one. */}}
{{- define "thopus.giteaRootURL" -}}
{{- include "thopus.giteaExternalURL" . | default (include "thopus.giteaURL" .) }}
{{- end }}

{{/*
gitea.database as GITEA__database__* settings, a dict (#124): sqlite3 in a
file on the volume, or postgres or mysql at host, whose password the pod reads
from existingSecret (thopus.giteaDatabasePassword), never rendered.
*/}}
{{- define "thopus.giteaDatabase" -}}
{{- $db := .Values.gitea.database | default dict }}
{{- $type := $db.type | default "sqlite3" }}
{{- if eq $type "sqlite3" }}
{{- toJson (dict
  "GITEA__database__DB_TYPE" "sqlite3"
  "GITEA__database__PATH" "/var/lib/gitea/data/gitea.db"
  "GITEA__database__SQLITE_JOURNAL_MODE" "WAL") }}
{{- else if has $type (list "postgres" "mysql") }}
{{- range list "host" "name" "user" "existingSecret" }}
{{- if not (get $db .) }}
{{- fail (printf "gitea.database.%s is required with gitea.database.type %s" . $type) }}
{{- end }}
{{- end }}
{{- $ssl := $db.sslMode | default "disable" }}
{{- if not (has $ssl (list "disable" "require" "verify-full")) }}
{{- fail (printf "gitea.database.sslMode %q must be disable, require or verify-full" $ssl) }}
{{- end }}
{{- toJson (dict
  "GITEA__database__DB_TYPE" $type
  "GITEA__database__HOST" $db.host
  "GITEA__database__NAME" $db.name
  "GITEA__database__USER" $db.user
  "GITEA__database__SSL_MODE" $ssl) }}
{{- else }}
{{- fail (printf "gitea.database.type %q must be sqlite3, postgres or mysql" $type) }}
{{- end }}
{{- end }}

{{/* The database password's env entry for Gitea's containers, or nothing with sqlite3. */}}
{{- define "thopus.giteaDatabasePassword" -}}
{{- $db := .Values.gitea.database | default dict }}
{{- if ne ($db.type | default "sqlite3") "sqlite3" }}
- name: GITEA__database__PASSWD
  valueFrom: {secretKeyRef: {name: {{ $db.existingSecret }}, key: {{ $db.existingSecretKey | default "password" }}}}
{{- end }}
{{- end }}

{{/* Labels of a Gitea-side part; the name is its app.kubernetes.io/name. */}}
{{- define "thopus.giteaLabels" -}}
app.kubernetes.io/name: {{ .name }}
app.kubernetes.io/instance: {{ .context.Release.Name }}
app.kubernetes.io/managed-by: {{ .context.Release.Service }}
app.kubernetes.io/part-of: {{ include "thopus.name" .context }}
helm.sh/chart: {{ .context.Chart.Name }}-{{ .context.Chart.Version | replace "+" "_" }}
{{- end }}

{{/* The admin Secret: the chart's, or gitea.admin.existingSecret. */}}
{{- define "thopus.giteaAdminSecret" -}}
{{- .Values.gitea.admin.existingSecret | default "gitea-admin" }}
{{- end }}

{{/* global.imagePullSecrets as a pod's imagePullSecrets, or nothing. */}}
{{- define "thopus.imagePullSecrets" -}}
{{- with .Values.global.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/*
gitea.auth.oidc with its defaults, as JSON, or nothing when unset (#613):
refused without issuerURL, clientID, existingSecret or gitea.externalURL,
naming the value, or with an issuer that isn't https.
*/}}
{{- define "thopus.giteaOIDC" -}}
{{- $oidc := dig "auth" "oidc" nil .Values.gitea }}
{{- if kindIs "map" $oidc }}
{{- range list "issuerURL" "clientID" "existingSecret" }}
{{- if not (get $oidc .) }}
{{- fail (printf "gitea.auth.oidc.%s is required: Gitea signs people in with it" .) }}
{{- end }}
{{- end }}
{{- if not (hasPrefix "https://" $oidc.issuerURL) }}
{{- fail "gitea.auth.oidc.issuerURL must be https: Gitea reads the issuer's discovery and keys from it" }}
{{- end }}
{{- if not (include "thopus.giteaExternalURL" .) }}
{{- fail "gitea.auth.oidc needs gitea.externalURL: the issuer sends people's browsers back to Gitea there" }}
{{- end }}
{{- $name := $oidc.name | default "sso" }}
{{- if not (regexMatch "^[A-Za-z0-9._-]+$" $name) }}
{{- fail (printf "gitea.auth.oidc.name %q must be letters, digits, '.', '_' or '-': it is part of the redirect URL" $name) }}
{{- end }}
{{- $map := $oidc.groupTeamMap | default dict }}
{{- if not (kindIs "map" $map) }}
{{- fail "gitea.auth.oidc.groupTeamMap must be {group: {organization: [team, ...]}}" }}
{{- end }}
{{- range $group, $orgs := $map }}
{{- if not (kindIs "map" $orgs) }}
{{- fail (printf "gitea.auth.oidc.groupTeamMap.%s must be {organization: [team, ...]}" $group) }}
{{- end }}
{{- range $org, $teams := $orgs }}
{{- if not (kindIs "slice" $teams) }}
{{- fail (printf "gitea.auth.oidc.groupTeamMap.%s.%s must be a list of teams" $group $org) }}
{{- end }}
{{- end }}
{{- end }}
{{- dict
  "name" $name
  "issuerURL" ($oidc.issuerURL | trimSuffix "/")
  "clientID" $oidc.clientID
  "existingSecret" $oidc.existingSecret
  "existingSecretKey" ($oidc.existingSecretKey | default "client-secret")
  "scopes" ($oidc.scopes | default (list "openid" "email" "profile"))
  "groupsClaim" ($oidc.groupsClaim | default "groups")
  "groupTeamMap" $map
  "adminGroup" ($oidc.adminGroup | default "") | toJson }}
{{- end }}
{{- end }}
