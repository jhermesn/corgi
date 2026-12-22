{{- define "corgi.name" -}}
{{ contains .Chart.Name .Release.Name | ternary .Release.Name (printf "%s-%s" .Release.Name .Chart.Name) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "corgi.selector" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "corgi.labels" -}}
{{ include "corgi.selector" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/* Hostname and Service port of each side, for the Ingress and the HTTPRoutes. */}}
{{- define "corgi.hosts" -}}
public: {{ (urlParse (required "Set baseURL to the address of the short links, for example https://go.example.com" .Values.baseURL)).host }}
admin: {{ required "Set adminHost to the hostname of the admin page" .Values.adminHost }}
{{- end }}
