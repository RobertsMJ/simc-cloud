{{- define "simc-chart.app.subscriberEnvName" }}
{{- $_ := required "simc-chart.app.subscriberEnvName: expected app context" .app -}}
{{- printf "%s-pub-env" .name }}
{{- end }}

{{- define "simc-chart.app.subscriberEnvPrefix" }}
{{- $_ := required "simc-chart.app.subscriberEnvPrefix: expected subscriber key" . -}}
{{- printf "%s_" (upper . | replace "-" "_") }}
{{- end }}

{{- define "simc-chart.app.subscriberData" }}
{{- $_ := required "simc-chart.app.subscriberData: expected app context" .app -}}
{{- range $key, $value := .app.subscriber }}
{{- $_ := required "simc-chart.app.subscriberData: expected stream name" $value.streamName -}}
{{- $_ := required "simc-chart.app.subscriberData: expected subject" $value.subject -}}
{{- $prefix := include "simc-chart.app.subscriberEnvPrefix" $key -}}
{{ printf "%sSUBSCRIBER_STREAM_NAME: %s" $prefix $value.streamName }}
{{ printf "%sSUBSCRIBER_SUBJECT: %s" $prefix $value.subject }}
{{- end }}
{{- end }}