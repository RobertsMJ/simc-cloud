{{/*
Postgres connection env vars as a list of EnvVar items for a container's `env:` for apps with a `db` block.
The connection string is read from the `uri` key of the CloudNativePG app Secret named by `db.existingSecret`
{{ include "simc-chart.postgres.env" $ }}
*/}}
{{- define "simc-chart.postgres.env" -}}
- name: DATABASE_URL
  valueFrom:
    secretKeyRef:
      name: {{ required "db.existingSecret is required" .app.db.existingSecret }}
      key: uri
{{- end }}
