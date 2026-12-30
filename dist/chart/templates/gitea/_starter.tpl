{{/*
The starter of a project made in the UI (spec.starter, docs/design.md, "Settings and
Account settings"; #944): what the operator makes a Job from. Hand-written, like
the seed. gitea/starter.yaml renders it with the chart's Gitea, and
catalog/starter.yaml without.
*/}}

{{/*
Which starter this release has: "gitea", "catalog", or nothing. Nothing where nobody
has the settings grant, as only its people make such projects: an OIDC install
without ui.auth.oidc.settingsGroups gets no right and no object of it.
*/}}
{{- define "thopus.starter" -}}
{{- if and .Values.ui.enabled (not .Values.rbac.namespaced) (include "thopus.uiSettings" .) }}
{{- if .Values.gitea.enabled }}
{{- "gitea" }}
{{- else if and .Values.catalog.enabled .Values.catalog.entries .Values.catalog.templates.url }}
{{- "catalog" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "thopus.starterName" -}}
{{- include "thopus.resourceName" (dict "suffix" "starter" "context" .) }}
{{- end }}

{{/* Where its Jobs run: beside the Secret they use. */}}
{{- define "thopus.starterNamespace" -}}
{{- if .Values.gitea.enabled }}{{ include "thopus.giteaNamespace" . }}{{ else }}{{ .Release.Namespace }}{{ end }}
{{- end }}

{{/*
The objects of one project, for the name the-starters-project, which
hack/seed/starter.sh sets to the project's: those of a gitea.projects entry with
nothing but a name, or of catalog.projects.
*/}}
{{- define "thopus.starterObjects" -}}
{{- $project := "the-starters-project" }}
{{- if .Values.gitea.enabled }}
{{- $values := deepCopy .Values }}
{{- $_ := set $values.gitea "projects" (list $project) }}
{{- include "thopus.catalogObjects" (dict "Values" $values "Release" .Release "Chart" .Chart "Capabilities" .Capabilities "Files" .Files "Template" .Template) }}
{{- else }}
{{- include "thopus.projectCatalog" (dict "context" . "project" $project "url" (include "thopus.catalogTemplatesURL" .)) }}
{{- end }}
{{- end }}

{{/*
Everything of the starter. The operator reads the one CronJob and makes Jobs of it,
with the project's name and UID in two annotations of the pod. What a Job may
do, and the Secret it reads, stand here and not in the operator.
*/}}
{{- define "thopus.starterManifests" -}}
{{- $name := include "thopus.starterName" . }}
{{- $ns := include "thopus.starterNamespace" . }}
{{- $labels := include "thopus.giteaLabels" (dict "name" "starter" "context" .) }}
{{- $seed := .Values.gitea.seed }}
{{- $gitea := .Values.gitea.enabled }}
{{- $objects := include "thopus.starterObjects" . | trim }}
apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ $name }}
  namespace: {{ $ns }}
  labels:
    {{- $labels | nindent 4 }}
data:
  objects.yaml: |
    {{- $objects | nindent 4 }}
---
# Never runs by itself: it is suspended, and without a project its script stops. Each
# upgrade changes the revision below, by which the operator knows that the projects
# it started need this release's catalog.
apiVersion: batch/v1
kind: CronJob
metadata:
  name: {{ $name }}
  namespace: {{ $ns }}
  labels:
    {{- $labels | nindent 4 }}
spec:
  suspend: true
  schedule: "0 0 1 1 *"
  concurrencyPolicy: Forbid
  jobTemplate:
    metadata:
      labels:
        {{- $labels | nindent 8 }}
    spec:
      backoffLimit: 1
      activeDeadlineSeconds: {{ add (mul 2 (int $seed.waitSeconds)) 300 }}
      ttlSecondsAfterFinished: 3600
      template:
        metadata:
          labels:
            {{- $labels | nindent 12 }}
          annotations:
            factory.thopus.io/release-revision: {{ .Release.Revision | quote }}
            factory.thopus.io/catalog-checksum: {{ $objects | sha256sum }}
        spec:
          serviceAccountName: {{ $name }}
          restartPolicy: Never
          {{- include "thopus.imagePullSecrets" . | nindent 10 }}
          securityContext:
            runAsNonRoot: true
            runAsUser: 65532
            runAsGroup: 65532
            seccompProfile:
              type: RuntimeDefault
          containers:
            - name: starter
              image: "{{ $seed.image.repository }}:{{ $seed.image.tag | default .Chart.AppVersion }}"
              imagePullPolicy: {{ $seed.image.pullPolicy }}
              command:
                - /usr/local/bin/starter.sh
                - /catalog/objects.yaml
                {{- if not $gitea }}
                - {{ include "thopus.catalogTemplatesURL" . | quote }}
                {{- end }}
              env:
                # The project the operator made the Job for.
                - name: PROJECT
                  valueFrom: {fieldRef: {fieldPath: "metadata.annotations['factory.thopus.io/starter-project']"}}
                - name: PROJECT_UID
                  valueFrom: {fieldRef: {fieldPath: "metadata.annotations['factory.thopus.io/starter-project-uid']"}}
                - name: CHART_PROJECTS
                  value: {{ concat (include "thopus.projectNames" . | fromJsonArray) (.Values.catalog.projects | default list) | uniq | join " " | quote }}
                {{- if $gitea }}
                - name: GITEA_URL
                  value: {{ include "thopus.giteaURL" . | quote }}
                - name: GITEA_WAIT
                  value: {{ $seed.waitSeconds | quote }}
                - name: GITEA_USERNAME
                  valueFrom: {secretKeyRef: {name: {{ include "thopus.giteaAdminSecret" . }}, key: username}}
                - name: GITEA_PASSWORD
                  valueFrom: {secretKeyRef: {name: {{ include "thopus.giteaAdminSecret" . }}, key: password}}
                {{- end }}
              resources:
                requests: {cpu: 50m, memory: 64Mi}
                limits: {memory: 256Mi}
              securityContext:
                allowPrivilegeEscalation: false
                readOnlyRootFilesystem: true
                capabilities:
                  drop: [ALL]
              volumeMounts:
                - name: tmp
                  mountPath: /tmp
                - name: catalog
                  mountPath: /catalog
                  readOnly: true
          volumes:
            - name: tmp
              emptyDir: {}
            - name: catalog
              configMap:
                name: {{ $name }}
---
# Bound nowhere by the chart: the operator binds it to ClusterRole {{ $name }} in a
# project's namespace while that project's Job runs.
apiVersion: v1
kind: ServiceAccount
metadata:
  name: {{ $name }}
  namespace: {{ $ns }}
  labels:
    {{- $labels | nindent 4 }}
---
# What a Job may do in its project meanwhile: what the seed may in one of
# gitea.projects, without making the Project.
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: {{ $name }}
  labels:
    {{- $labels | nindent 4 }}
rules:
  - apiGroups: [factory.thopus.io]
    resources: [projects]
    verbs: [get]
{{- if $gitea }}
  - apiGroups: [""]
    resources: [secrets]
    verbs: [create]
  - apiGroups: [""]
    resources: [secrets]
    resourceNames: [gitea-credentials, gitea-organization]
    verbs: [get, update, patch]
  - apiGroups: [factory.thopus.io]
    resources: [gitproviders, agents, frameworks, standards, computes, deployments, connectors, bundles, domains, testenvironments]
    verbs: [get, list, create, patch]
{{- else }}
  - apiGroups: [factory.thopus.io]
    resources: [frameworks, standards, computes, deployments, connectors, domains, bundles]
    verbs: [get, list, create, patch]
{{- end }}
---
# What the operator may do for it, here and in no other namespace: read the one
# CronJob, make a Job and look at it. RBAC can't say what a Job it makes looks like.
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: {{ $name }}-operator
  namespace: {{ $ns }}
  labels:
    {{- $labels | nindent 4 }}
rules:
  - apiGroups: [batch]
    resources: [cronjobs]
    resourceNames: [{{ $name }}]
    verbs: [get]
  - apiGroups: [batch]
    resources: [jobs]
    verbs: [get, create]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: {{ $name }}-operator
  namespace: {{ $ns }}
  labels:
    {{- $labels | nindent 4 }}
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: {{ $name }}-operator
subjects:
  - kind: ServiceAccount
    name: {{ include "thopus.serviceAccountName" . }}
    namespace: {{ .Release.Namespace }}
---
# The operator doesn't hold all of ClusterRole {{ $name }} itself, so it needs this to
# bind it: that one and no other.
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: {{ $name }}-operator
  labels:
    {{- $labels | nindent 4 }}
rules:
  - apiGroups: [rbac.authorization.k8s.io]
    resources: [clusterroles]
    resourceNames: [{{ $name }}]
    verbs: [bind]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: {{ $name }}-operator
  labels:
    {{- $labels | nindent 4 }}
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: {{ $name }}-operator
subjects:
  - kind: ServiceAccount
    name: {{ include "thopus.serviceAccountName" . }}
    namespace: {{ .Release.Namespace }}
{{- end }}
