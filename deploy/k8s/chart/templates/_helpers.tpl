{{/*
Expand the name of the chart.
*/}}
{{- define "pes-multiuser.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "pes-multiuser.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
Component names
*/}}
{{- define "pes-multiuser.backendFullname" -}}
{{- printf "%s-backend" (include "pes-multiuser.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "pes-multiuser.webFullname" -}}
{{- printf "%s-web" (include "pes-multiuser.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Common labels (không chứa dữ liệu nhạy cảm như user_id, file_id, token)
*/}}
{{- define "pes-multiuser.labels" -}}
app.kubernetes.io/name: {{ include "pes-multiuser.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/part-of: pes-multiuser
app.kubernetes.io/environment: {{ .Values.global.environment }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Selector labels
*/}}
{{- define "pes-multiuser.backendSelectorLabels" -}}
app.kubernetes.io/name: {{ include "pes-multiuser.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: backend
{{- end -}}

{{- define "pes-multiuser.webSelectorLabels" -}}
app.kubernetes.io/name: {{ include "pes-multiuser.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: web
{{- end -}}
