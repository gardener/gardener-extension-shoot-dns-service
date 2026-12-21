{{/* vim: set filetype=mustache: */}}
{{/*
Expand the name of the chart.
*/}}
{{- define "service.name" -}}
{{- default "shoot-dns-service" .Values.serviceName | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "service.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Create next generation config
*/}}
{{- define "next-generation-config"}}
apiVersion: config.dns.gardener.cloud/v1alpha1
kind: DNSManagerConfiguration
class: {{ .Values.nextGeneration.dnsClass }}
logFormat: json
logLevel: info
clientConnection:
  kubeconfig: /var/run/secrets/gardener.cloud/shoot/generic-kubeconfig/kubeconfig
controlPlaneClientConnection:
  kubeconfig: IN-CLUSTER
controllers:
  dnsProvider:
    namespace: {{ .Release.Namespace }}
    migrationMode: true
    {{- if .Values.disableProviderTypes }}
    disabledProviderTypes:
    {{- range .Values.disableProviderTypes }}
    - {{ . }}
    {{- end }}
    {{- end }}
    {{- $gcpSATokenURLs := and .Values.providerConfig .Values.providerConfig.gcp .Values.providerConfig.gcp.allowedTokenURLs }}
    {{- $gcpWI := or .Values.workloadIdentity.gcp.allowedTokenURLs .Values.workloadIdentity.gcp.allowedServiceAccountImpersonationURLRegExps }}
    {{- if (or $gcpWI $gcpSATokenURLs) }}
    gcpConfig:
      {{- if $gcpWI }}
      workloadIdentityConfig:
        {{- if .Values.workloadIdentity.gcp.allowedTokenURLs }}
        allowedTokenURLs:
        {{- range .Values.workloadIdentity.gcp.allowedTokenURLs }}
        - {{ . }}
        {{- end }}
        {{- end }}
        {{- if .Values.workloadIdentity.gcp.allowedServiceAccountImpersonationURLRegExps }}
        allowedServiceAccountImpersonationURLRegExps:
        {{- range .Values.workloadIdentity.gcp.allowedServiceAccountImpersonationURLRegExps }}
        - {{ . }}
        {{- end }}
        {{- end }}
      {{- end }}
      {{- if $gcpSATokenURLs }}
      serviceAccountConfig:
        allowedTokenURLs:
        {{- range .Values.providerConfig.gcp.allowedTokenURLs }}
        - {{ . }}
        {{- end }}
      {{- end }}
    {{- end }}
    {{- if (and .Values.providerConfig .Values.providerConfig.openstackDesignate .Values.providerConfig.openstackDesignate.allowedAuthURLs) }}
    openStackConfig:
      allowedAuthURLs:
      {{- range .Values.providerConfig.openstackDesignate.allowedAuthURLs }}
      - {{ . }}
      {{- end }}
    {{- end }}
    {{- if (and .Values.providerConfig .Values.providerConfig.gdc (or .Values.providerConfig.gdc.allowedTokenURIs .Values.providerConfig.gdc.allowedOrgClusterURLs)) }}
    gdcConfig:
      {{- if .Values.providerConfig.gdc.allowedTokenURIs }}
      allowedTokenURIs:
      {{- range .Values.providerConfig.gdc.allowedTokenURIs }}
      - {{ . }}
      {{- end }}
      {{- end }}
      {{- if .Values.providerConfig.gdc.allowedOrgClusterURLs }}
      allowedOrgClusterURLs:
      {{- range .Values.providerConfig.gdc.allowedOrgClusterURLs }}
      - {{ . }}
      {{- end }}
      {{- end }}
    {{- end }}
  source:
    sourceClass: {{ .Values.dnsClass }}
    targetClass: {{ .Values.nextGeneration.dnsClass }}
    targetNamespace: {{ .Release.Namespace }}
    targetLabels:
      gardener.cloud/shoot-id: {{ .Values.creatorLabelValue }}
    targetClusterID: {{ .Values.seedId }}
    sourceClusterID: {{ .Values.shootId }}
    {{ if .Values.dnsProviderReplication.enabled }}
    dnsProviderReplication: true
    {{ if .Values.dnsProviderReplication.namespaceRestrictionEnabled }}
    dnsProviderNamespaceRestriction: true
    {{ end }}
    {{ end }}
leaderElection:
  leaderElect: true
  resourceName: shoot-dns-service
  resourceNamespace: kube-system
deployCRDs: true
conditionalDeployCRDs: true
addShootNoCleanupLabelToCRDs: true
{{- end}}