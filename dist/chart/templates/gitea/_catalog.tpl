{{/*
The objects the seed applies in place (hack/seed/catalog.sh): each project's
GitProvider, catalog entries and bundles, and Agents, rendered into ConfigMap thopus-catalog
(catalog-configmap.yaml). Not release objects: on an install their kinds exist
only once the release's CRDs do. Not hooks: Helm re-creates a hook on every
upgrade, so running Tasks would lose their Agent and Git steps their
GitProvider, and hand edits would be lost (docs/plans/done/upgrade-in-place.md).
*/}}
{{- define "thopus.catalogObjects" -}}
{{- if .Values.gitea.enabled }}
{{- range include "thopus.projects" . | fromJsonArray }}
---
# Project {{ .name }} scaffolds into its organization in the release's Gitea,
# with the token the seed stored.
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata:
  name: gitea
  namespace: {{ .name }}
  labels:
    app.kubernetes.io/managed-by: thopus-chart
    app.kubernetes.io/instance: {{ $.Release.Name }}
spec:
  provider: gitea
  url: {{ include "thopus.giteaURL" $ | quote }}
  owner: {{ .name | quote }}
  credentialsSecretRef:
    name: gitea-credentials
  {{- with .packages }}
  packages:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- include "thopus.gitProviderCIWith" (dict "context" $ "publicURL" (include "thopus.giteaPublicURL" $)) | nindent 2 }}
{{- end }}
{{- end }}
{{- if and .Values.gitea.enabled .Values.catalog.enabled }}
{{- range $project := include "thopus.projectNames" . | fromJsonArray }}
{{- include "thopus.projectCatalog" (dict "context" $ "project" $project "url" "") }}
{{- end }}
{{- end }}
{{- if and .Values.gitea.enabled .Values.testEnvironments.browser.enabled }}
{{- $b := .Values.testEnvironments.browser }}
{{- range $project := include "thopus.projectNames" . | fromJsonArray }}
---
# Project {{ $project }}'s browser (docs/plans/done/test-environments.md, T14): a
# pod per lease, which a run of an issue labelled env/browser takes.
apiVersion: factory.thopus.io/v1beta1
kind: TestEnvironment
metadata:
  name: browser
  namespace: {{ $project }}
  labels:
    app.kubernetes.io/managed-by: thopus-chart
    app.kubernetes.io/instance: {{ $.Release.Name }}
spec:
  description: {{ $b.description | quote }}
  local:
    image: {{ printf "%s:%s" $b.image.repository ($b.image.tag | default $.Chart.AppVersion) | quote }}
    {{- with $b.resources }}
    resources:
      {{- toYaml . | nindent 6 }}
    {{- end }}
  {{- with $b.limits }}
  limits:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $b.ci }}
  ci:
    {{- toYaml . | nindent 4 }}
  {{- end }}
{{- end }}
{{- end }}
{{- if and .Values.gitea.enabled .Values.agents.enabled }}
{{- $a := .Values.agents }}
{{- $image := include "thopus.agentImage" . }}
{{- range $project := include "thopus.projectNames" . | fromJsonArray }}
{{- range $role := list "planner" "implementer" "reviewer" }}
{{- $agent := get $a $role }}
{{- if regexMatch "(?i)fable" $agent.model }}
{{- fail (printf "agents.%s.model: %s is a Fable model, which the factory never uses" $role $agent.model) }}
{{- end }}
{{- $spec := include "thopus.roleAgentSpec" (dict "role" $role "agent" $agent "image" $image "credentialsSecret" $a.credentialsSecret) }}
---
# Project {{ $project }}'s {{ $role }}: Claude Code reading Secret
# {{ $a.credentialsSecret }}, which the person creates.
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata:
  name: {{ $role }}
  namespace: {{ $project }}
  labels:
    app.kubernetes.io/managed-by: thopus-chart
    app.kubernetes.io/instance: {{ $.Release.Name }}
  annotations:
    {{- include "thopus.releaseSpec" $spec | nindent 4 }}
spec:
  {{- $spec | trim | nindent 2 }}
{{- end }}
{{- with $a.standIn }}
{{- if .enabled }}
{{- $spec := include "thopus.standInSpec" (dict "agent" . "image" $image) }}
---
# Project {{ $project }}'s stand-in: no model and no token, for trying the loop.
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata:
  name: stand-in
  namespace: {{ $project }}
  labels:
    app.kubernetes.io/managed-by: thopus-chart
    app.kubernetes.io/instance: {{ $.Release.Name }}
  annotations:
    {{- include "thopus.releaseSpec" $spec | nindent 4 }}
spec:
  {{- $spec | trim | nindent 2 }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
The release's agent image (agents.image): the one the chart's Agents name, and
the operator's --agent-image, which an Agent without an image runs.
*/}}
{{- define "thopus.agentImage" -}}
{{- printf "%s:%s" .Values.agents.image.repository (.Values.agents.image.tag | default .Chart.AppVersion | toString) }}
{{- end }}

{{/*
What the release sets in an Agent's spec, on the Agent, as JSON. The seed leaves out of
spec what a person chose in the UI (hack/seed/catalog.sh), and never out of
this: it is what "Back to the release's choice" goes back to.
*/}}
{{- define "thopus.releaseSpec" -}}
factory.thopus.io/release-spec: {{ fromYaml . | toJson | quote }}
{{- end }}

{{/* The spec of the planner, the implementer and the reviewer. */}}
{{- define "thopus.roleAgentSpec" -}}
displayName: {{ printf "Claude Code, %s (%s)" (.agent.model | trimPrefix "claude-" | splitList "-" | first | title) .role | quote }}
description: {{ .agent.description | quote }}
image: {{ .image | quote }}
harness: claude-code
model: {{ .agent.model | quote }}
credentialsSecretRef:
  name: {{ .credentialsSecret }}
maxRounds: {{ .agent.maxRounds }}
timeoutMinutes: {{ .agent.timeoutMinutes }}
{{- with .agent.resources }}
resources:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/* The spec of the stand-in. */}}
{{- define "thopus.standInSpec" -}}
displayName: Stand-in
description: {{ .agent.description | quote }}
image: {{ .image | quote }}
harness: stand-in
maxRounds: {{ .agent.maxRounds }}
timeoutMinutes: {{ .agent.timeoutMinutes }}
{{- with .agent.resources }}
resources:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/*
The ci block of every GitProvider the chart renders: a pool of single-job
runner pods per label of runners.* whose pool.size is above 0, on that
runner's image and resources, kept by the operator in the project's
namespace. Without it a project's checks have no runner: the shared runners
serve the templates organization only (#1698). Empty when no label has a pool.
*/}}
{{- define "thopus.gitProviderCI" -}}
{{- include "thopus.gitProviderCIWith" (dict "context" . "publicURL" "") }}
{{- end }}

{{/*
thopus.gitProviderCI with a publicURL, the Git host's address from outside
the cluster (#121): the chart's Gitea's GitProviders pass
thopus.giteaPublicURL, so remote test environments run CI jobs.
*/}}
{{- define "thopus.gitProviderCIWith" -}}
{{- $ := .context }}
{{- $publicURL := .publicURL }}
{{- $pools := list }}
{{- range $label, $r := $.Values.runners }}
{{- if $r.pool }}{{ if gt (int $r.pool.size) 0 }}{{ $pools = append $pools $label }}{{ end }}{{ end }}
{{- end }}
{{- if $pools -}}
ci:
  giteaActions:
{{- with $publicURL }}
    publicURL: {{ . | quote }}
{{- end }}
    runners:
{{- range $label := $pools }}
{{- $r := index $.Values.runners $label }}
      - label: {{ $label }}
        image: {{ printf "%s:%s" $r.image.repository ($r.image.tag | default $.Chart.AppVersion) | quote }}
        size: {{ int $r.pool.size }}
{{- if $r.goCache }}
        goCache: true
{{- else if $r.freshGoCache }}
        freshGoCache: true
{{- end }}
{{- with $r.resources }}
        resources:
          {{- toYaml . | nindent 10 }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
The catalog entries and bundles of one project, from catalog.entries and
catalog.bundles. With url empty each template is a repository of its own in
the chart's Gitea, templates/<name> at tag <version>, as the seed pushes them;
with a url they are tags <name>/<version> of that one repository, as
hack/seed/push-templates.sh pushes them (#779).
*/}}
{{- define "thopus.projectCatalog" -}}
{{- $ := .context }}
{{- $project := .project }}
{{- $url := .url }}
{{- range $.Values.catalog.entries }}
---
{{- if $url }}
# Project {{ $project }}'s catalog entry {{ .name }}: its template is a tag of
# catalog.templates.url.
{{- else }}
# Project {{ $project }}'s catalog entry {{ .name }}: the template the seed
# pushed to the templates organization, pinned to its tag. The template is
# named like the entry unless the entry's template says otherwise (the Domain
# webshop is templates/webshop-domain).
{{- end }}
apiVersion: factory.thopus.io/v1beta1
kind: {{ .kind }}
metadata:
  name: {{ .name }}
  namespace: {{ $project }}
  labels:
    app.kubernetes.io/managed-by: thopus-chart
    app.kubernetes.io/instance: {{ $.Release.Name }}
spec:
  {{- toYaml (omit .spec "template") | nindent 2 }}
  template:
    {{- $template := .template | default .name }}
    {{- $ref := required (printf "catalog.entries: %s needs a ref, a tag the seed pushes" .name) .ref }}
    {{- if $url }}
    url: {{ $url | quote }}
    ref: {{ printf "%s/%s" $template $ref | quote }}
    {{- else }}
    url: {{ printf "%s/templates/%s" (include "thopus.giteaURL" $) $template | quote }}
    ref: {{ $ref | quote }}
    {{- end }}
{{- end }}
{{- range $.Values.catalog.bundles }}
---
# Project {{ $project }}'s bundle {{ .name }}: entries above picked together,
# which a Unit names with bundleRef instead of its four sides.
apiVersion: factory.thopus.io/v1beta1
kind: Bundle
metadata:
  name: {{ .name }}
  namespace: {{ $project }}
  labels:
    app.kubernetes.io/managed-by: thopus-chart
    app.kubernetes.io/instance: {{ $.Release.Name }}
spec:
  {{- toYaml (required (printf "catalog.bundles: %s needs a spec with frameworkRef" .name) .spec) | nindent 2 }}
{{- end }}
{{- end }}

{{/*
The projects of catalog.projects as a JSON list, without those of
gitea.projects, whose catalog the seed applies. Empty with catalog.enabled off.
*/}}
{{- define "thopus.catalogProjects" -}}
{{- $names := list }}
{{- if .Values.catalog.enabled }}
{{- $gitea := list }}
{{- if .Values.gitea.enabled }}{{ $gitea = include "thopus.projectNames" . | fromJsonArray }}{{ end }}
{{- range .Values.catalog.projects }}
{{- if not (has . $gitea) }}{{ $names = append $names . }}{{ end }}
{{- end }}
{{- end }}
{{- $names | uniq | toJson }}
{{- end }}

{{/* catalog.templates.url, refused unless it is one a template.url may be. */}}
{{- define "thopus.catalogTemplatesURL" -}}
{{- $url := .Values.catalog.templates.url | default "" | trimSuffix "/" }}
{{- if not (regexMatch "^https?://[^/@]+/.+$" $url) }}
{{- fail (printf "catalog.templates.url %q must be the http(s) address of a Git repository, without a user or token" $url) }}
{{- end }}
{{- $url }}
{{- end }}
