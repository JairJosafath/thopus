{{/*
The UI. Hand-written: the helm plugin generates only from
dist/install.yaml, which holds config/default, not config/ui.
*/}}
{{- define "thopus.uiName" -}}
{{- include "thopus.resourceName" (dict "suffix" "ui" "context" .) }}
{{- end }}

{{- define "thopus.uiSelectorLabels" -}}
app.kubernetes.io/name: {{ include "thopus.name" . }}-ui
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
ui.replicas, refused above 1 with oidc sign-in: a pod keeps its signed-in
sessions and the key sealing a sign-in in flight in its memory (ui/oidc.mjs),
so another pod would not know them (#124).
*/}}
{{- define "thopus.uiReplicas" -}}
{{- $n := int (.Values.ui.replicas | default 1) }}
{{- if lt $n 1 }}
{{- fail (printf "ui.replicas %v must be 1 or more" .Values.ui.replicas) }}
{{- end }}
{{- if and (gt $n 1) (eq (include "thopus.uiActions" .) "oidc") }}
{{- fail "ui.replicas above 1 needs ui.auth without oidc: each UI pod keeps its sign-ins in its own memory" }}
{{- end }}
{{- $n }}
{{- end }}

{{- define "thopus.uiLabels" -}}
{{ include "thopus.uiSelectorLabels" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: {{ include "thopus.name" . }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version | replace "+" "_" }}
{{- end }}

{{/*
ui.components as JSON: an empty namespace is the release's, and the ui entry's
empty selector is the UI's own selector labels. With gitea.enabled, Gitea and the
CI runners follow; the UI sums the runners' CPU as CI's (key runner). With
chat.enabled, thopus-chat and the in-cluster homeserver.
*/}}
{{- define "thopus.uiComponents" -}}
{{- $out := list }}
{{- range .Values.ui.components }}
{{- $c := deepCopy . }}
{{- if not $c.namespace }}
{{- $_ := set $c "namespace" $.Release.Namespace }}
{{- end }}
{{- if and (eq $c.key "ui") (not $c.selector) }}
{{- $_ := set $c "selector" (printf "app.kubernetes.io/name=%s-ui,app.kubernetes.io/instance=%s" (include "thopus.name" $) $.Release.Name) }}
{{- end }}
{{- $out = append $out $c }}
{{- end }}
{{- if .Values.gitea.enabled }}
{{- $ns := include "thopus.giteaNamespace" . }}
{{- $sel := printf "app.kubernetes.io/instance=%s" .Release.Name }}
{{- $out = append $out (dict "key" "gitea" "name" "Gitea" "role" "Holds the templates and the Unit repositories" "namespace" $ns "selector" (printf "app.kubernetes.io/name=gitea,%s" $sel)) }}
{{- $out = append $out (dict "key" "runner" "name" "CI runners" "role" "Run Unit CI jobs" "namespace" $ns "selector" (printf "app.kubernetes.io/component=ci-runner,%s" $sel)) }}
{{- end }}
{{- if .Values.chat.enabled }}
{{- $sel := printf "app.kubernetes.io/instance=%s" .Release.Name }}
{{- $out = append $out (dict "key" "chat" "name" "thopus-chat" "role" "Posts in the Chats' Matrix rooms and runs their commands" "namespace" .Release.Namespace "selector" (printf "app.kubernetes.io/name=%s-chat,%s" (include "thopus.name" .) $sel)) }}
{{- if include "thopus.matrixEnabled" . }}
{{- $out = append $out (dict "key" "matrix" "name" "Matrix homeserver" "role" "Holds the Chats' rooms" "namespace" .Release.Namespace "selector" (printf "app.kubernetes.io/name=%s-matrix,%s" (include "thopus.name" .) $sel)) }}
{{- end }}
{{- end }}
{{- toJson $out }}
{{- end }}

{{/*
Whether the built-in account signs people in (docs/plans/settings-in-the-ui.md,
"The first key"; ui/account.mjs): on unless ui.auth.account.enabled is false, and never
beside ui.auth.oidc (even empty) or a host name, where the chart renders nothing
of it. A values file from before the setting (helm upgrade --reuse-values)
gets it too: without it, whoever reaches the port writes.
*/}}
{{- define "thopus.uiAccount" -}}
{{- $account := dig "auth" "account" nil .Values.ui }}
{{- if not (or (kindIs "invalid" $account) (kindIs "map" $account)) }}
{{- fail (printf "ui.auth.account is %v, not a table: set ui.auth.account.enabled" $account) }}
{{- end }}
{{- if and .Values.ui.enabled (not (kindIs "map" (dig "auth" "oidc" nil .Values.ui))) }}
{{- if and (not (include "thopus.uiAllowedHosts" .)) (dig "auth" "account" "enabled" true .Values.ui) }}true{{ end }}
{{- end }}
{{- end }}

{{/*
The Secret that holds the built-in account: ui/account.mjs has the name fixed.
*/}}
{{- define "thopus.uiAccountSecret" -}}
thopus-ui-account
{{- end }}

{{/*
How the UI acts (design.md, UI actions), the server's UI_ACTIONS: account with
the built-in account, every write as thopus:owner once signed in; else empty with
ui.actions.enabled off; oidc with ui.auth.oidc set (even empty), every write as the person
signed in; else service-account, over port-forward. Behind an Ingress
(ui.allowedHosts or ui.ingress) the ServiceAccount never acts: anything else
that reaches the pod could act through it.
*/}}
{{- define "thopus.uiActions" -}}
{{- if include "thopus.uiAccount" . }}account
{{- else if dig "actions" "enabled" false .Values.ui }}
{{- if kindIs "map" (dig "auth" "oidc" nil .Values.ui) }}
{{- $oidc := .Values.ui.auth.oidc }}
{{- range list "issuerURL" "clientID" "existingSecret" }}
{{- if not (get $oidc .) }}
{{- fail (printf "ui.auth.oidc.%s is required: the UI signs people in with it" .) }}
{{- end }}
{{- end }}
{{- if not (hasPrefix "https://" $oidc.issuerURL) }}
{{- fail "ui.auth.oidc.issuerURL must be https: the UI reads the issuer's keys from it" }}
{{- end }}oidc
{{- else if include "thopus.uiAllowedHosts" . }}
{{- fail "ui.actions.enabled with ui.allowedHosts or ui.ingress needs ui.auth.oidc: behind an Ingress the UI acts only as a person signed in" }}
{{- else }}service-account
{{- end }}
{{- end }}
{{- end }}

{{/*
The model keys the UI takes, write-only (ui/credentials.mjs): ui.credentials
joined with commas, only with the UI acting as the person signed in (oidc or
account); empty otherwise. Each must be a Secret's name, and none the account's own.
*/}}
{{- define "thopus.uiCredentials" -}}
{{- $actions := include "thopus.uiActions" . }}
{{- if or (eq $actions "oidc") (eq $actions "account") }}
{{- $names := list }}
{{- range .Values.ui.credentials | default list }}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$" (toString .)) }}
{{- fail (printf "ui.credentials: %q is not a Secret's name" (toString .)) }}
{{- end }}
{{- if and (eq $actions "account") (eq (toString .) (include "thopus.uiAccountSecret" $)) }}
{{- fail (printf "ui.credentials: %s holds the UI's own sign-in, and is no place for a model key" .) }}
{{- end }}
{{- $names = append $names (toString .) }}
{{- end }}
{{- $names | uniq | join "," }}
{{- end }}
{{- end }}

{{/*
Who has the settings grant (docs/plans/settings-in-the-ui.md, step 8), as JSON with
users and groups: thopus:owner with the built-in account, ui.auth.oidc.settingsGroups
with oidc and the actions on. Empty when nobody has it, and then nothing of the grant
renders but the policies. No system: group, which is never what an install means.
*/}}
{{- define "thopus.uiSettings" -}}
{{- $actions := include "thopus.uiActions" . }}
{{- if eq $actions "account" }}
{{- dict "users" (list "thopus:owner") "groups" list | toJson }}
{{- else if eq $actions "oidc" }}
{{- $prefix := include "thopus.uiOIDC" (list .Values.ui.auth.oidc "groupsPrefix" "oidc:") }}
{{- $groups := list }}
{{- range .Values.ui.auth.oidc.settingsGroups | default list }}
{{- $group := printf "%s%s" $prefix (toString .) }}
{{- if or (eq (toString .) "") (hasPrefix "system:" $group) }}
{{- fail (printf "ui.auth.oidc.settingsGroups: %q can't have the settings grant: name a group of people at the issuer" $group) }}
{{- end }}
{{- $groups = append $groups $group }}
{{- end }}
{{- with $groups | uniq }}
{{- dict "users" list "groups" . | toJson }}
{{- end }}
{{- end }}
{{- end }}

{{/*
A ui.auth.oidc setting, or its default when unset: "" is a setting, so an
empty prefix stays empty. Takes (list $oidc key default).
*/}}
{{- define "thopus.uiOIDC" -}}
{{- $oidc := index . 0 }}{{- $key := index . 1 }}
{{- if hasKey $oidc $key }}{{ get $oidc $key }}{{ else }}{{ index . 2 }}{{ end }}
{{- end }}

{{/*
The default sessionBinaryURL, where a scaffolded devcontainer's thopus-session
feature downloads the Session client. The UI image carries the client for
linux amd64 and arm64 and serves it under /downloads/ (ui/Dockerfile), so a
release of the private repository needs no GitHub login to download it
(#1151): behind an Ingress (thopus.uiAllowedHosts) its first host over
ui.sessionBinaryScheme (https unless set, #1704), else the port-forward's
localhost and the UI's port. With the UI off, the binaries
attached to this chart's GitHub release.
*/}}
{{- define "thopus.sessionBinaryURL" -}}
{{- if not .Values.ui.enabled -}}
https://github.com/JairJosafath/thopus/releases/download/v{{ .Chart.AppVersion }}/thopus-session-linux-${arch}
{{- else if include "thopus.uiAllowedHosts" . -}}
{{ .Values.ui.sessionBinaryScheme | default "https" }}://{{ first (splitList "," (include "thopus.uiAllowedHosts" .)) }}/downloads/thopus-session-linux-${arch}
{{- else -}}
http://localhost:{{ .Values.ui.service.port }}/downloads/thopus-session-linux-${arch}
{{- end -}}
{{- end }}

{{/*
The host names the UI answers besides localhost, comma-separated, the
server's UI_ALLOWED_HOSTS: ui.ingress.host first when ui.ingress.enabled,
then ui.allowedHosts. Empty: the UI is reached by port-forward only.
*/}}
{{- define "thopus.uiAllowedHosts" -}}
{{- $hosts := list }}
{{- if dig "ingress" "enabled" false .Values.ui }}
{{- $host := dig "ingress" "host" "" .Values.ui }}
{{- if not $host }}
{{- fail "ui.ingress.enabled needs ui.ingress.host, the host name the Ingress serves the UI at" }}
{{- end }}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$" $host) }}
{{- fail (printf "ui.ingress.host %q must be a host name, with no scheme, port or path" $host) }}
{{- end }}
{{- $hosts = append $hosts $host }}
{{- end }}
{{- range .Values.ui.allowedHosts }}
{{- if not (has . $hosts) }}
{{- $hosts = append $hosts . }}
{{- end }}
{{- end }}
{{- join "," $hosts }}
{{- end }}
