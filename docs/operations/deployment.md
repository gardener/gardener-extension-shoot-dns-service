# Gardener DNS Management for Shoots

## Introduction
Gardener allows Shoot clusters to request DNS names for Ingresses and Services out of the box. 
To support this the gardener must be installed with the `shoot-dns-service`
extension.
This extension uses the seed's dns management infrastructure to maintain DNS
names for shoot clusters. So, far only the external DNS domain of a shoot
(already used for the kubernetes api server and ingress DNS names) can be used
for managed DNS names.

## Operator Extension

Using an operator extension resource (`extension.operator.gardener.cloud`) is the recommended way to deploy the `shoot-dns-service` extension.

An example of an `operator` extension resource can be found at [extension-shoot-dns-service.yaml](../../example/extension-shoot-dns-service.yaml).

It is possible to decide whether the extension should be always available for all shoots or whether the extension must be separately enabled per shoot.
To enable the extension for all shoots, the `autoEnable` field must be set to `[shoot]` in the `Extension` resource.

```yaml
apiVersion: operator.gardener.cloud/v1alpha1
kind: Extension
metadata:
  annotations:
    security.gardener.cloud/pod-security-enforce: baseline
  name: extension-shoot-dns-service
spec:
  deployment:
    admission:
      runtimeCluster:
        helm:
          ociRepository:
            ref: ... # OCI reference to the Helm chart
      virtualCluster:
        helm:
          ociRepository:
            ref: ... # OCI reference to the Helm chart
    extension:
      helm:
        ociRepository:
          ref: ... # OCI reference to the Helm chart
        values:
        # controllers:
        #   lifecycle:
        #     concurrentSyncs: 5
        #   healthcheck:
        #     concurrentSyncs: 5
        #   heartbeat:
        #     renewIntervalSeconds: 30
        #   replication:
        #     concurrentSyncs: 5
        
        #defaultExternalProviderEntriesQuota: 100      # the DNS entries quota for the 'external' provider when using the default domain (0 = unlimited). Shoots can override this via annotation within limits set by 'defaultExternalProviderEntriesQuotaMax'.
        #defaultExternalProviderEntriesQuotaMax: 200   # maximum allowed quota when shoots override via annotation 'service.dns.extensions.gardener.cloud/default-external-provider-entries-quota'. 0 means the default quota is also the maximum (default). Prevents accidentally setting unreasonably high quotas.

        # dnsClass: my-dns-class                       # (default "garden") dns class for source resources on shoot cluster 
        # dnsProviderReplication:
        #   enabled: true                              # (default false) If set to true, the provider replication is enabled for all shoots by default. Otherwise, it must be enabled in the shoot extension provider config.

  resources:
  - autoEnable:
    - shoot # if set, the extension is enabled for all shoots by default
    clusterCompatibility:
    - shoot
    kind: Extension
    type: shoot-dns-service
    workerlessSupported: true
```

### Overwriting the GCP `WorkloadIdentity` validation configuration

The default GCP `WorkloadIdentity` configuration can be overwritten in the `Extension` resource, e.g.

```yaml
apiVersion: operator.gardener.cloud/v1alpha1
kind: Extension
metadata:
  name: extension-shoot-dns-service
spec:
  deployment:
    extension:
      values:
        workloadIdentity:
          gcp:
            allowedTokenURLs:
            - https://sts.googleapis.com/v1/token # default value
            allowedServiceAccountImpersonationURLRegExps:
            - ^https://iamcredentials\.googleapis\.com/v1/projects/-/serviceAccounts/.+:generateAccessToken$ # default value
```

> [!NOTE]
> Please note that the overwritten GCP `WorkloadIdentity` validation configuration is only available with the next-generation dns-controller-manager (currently enabled with the `useNextGenerationController` field in the extension provider config of the shoot manifest).
> For the legacy dns-controller-manager, the default GCP `WorkloadIdentity` configuration is always used and cannot be overwritten.

### Restricting provider endpoint URLs with allow-lists

To prevent credentials from being sent to arbitrary endpoints, the URLs that tenants can specify in DNS provider secrets
can be restricted with allow-lists in the `Extension` resource, e.g.

```yaml
apiVersion: operator.gardener.cloud/v1alpha1
kind: Extension
metadata:
  name: extension-shoot-dns-service
spec:
  deployment:
    extension:
      values:
        providerConfig:
          gcp:
            allowedTokenURLs:          # restricts `token_uri` of `google-clouddns` service account credentials
            - https://oauth2.googleapis.com/token
          openstackDesignate:
            allowedAuthURLs:           # restricts `OS_AUTH_URL` of `openstack-designate` providers
            - https://identity-3.example.com
          gdc:
            allowedTokenURIs:          # restricts the token URI of `gdch-dns` providers (https only)
            - https://sts.example.com
            allowedOrgClusterURLs:     # restricts the org cluster URL of `gdch-dns` providers (https only)
            - https://org-cluster.example.com
```

Entries must be origin URLs (`scheme://host[:port]`, optionally with a path).
For OpenStack Designate and GDC, only the origin is compared and a path is ignored.
For GCP, the `token_uri` must match an entry exactly.
An empty or missing list allows any URL, except for GCP: there it defaults to `https://oauth2.googleapis.com/token` and `https://accounts.google.com/o/oauth2/token`.
An entry that is not a valid origin URL (or not `https` for the GDC lists) makes the next-generation dns-controller-manager fail on start-up.

> [!IMPORTANT]
> The allow-lists are only supported by the next-generation dns-controller-manager (currently enabled with the `useNextGenerationController` field in the extension provider config of the shoot manifest).
> Shoots using the legacy dns-controller-manager do not enforce them and accept any URL.


## Shoot Extension

Additional configuration for the `shoot-dns-service` extension can be provided in the shoot manifest.

```yaml
Kind: Shoot
...
spec:
  extensions:
    - type: shoot-dns-service
      providerConfig:
        apiVersion: service.dns.extensions.gardener.cloud/v1alpha1
        kind: DNSConfig
        ...
```

See the following sections for details on the possible configuration options.

### Providing Base Domains usable for a Shoot

So, far only the external DNS domain of a shoot already used
for the kubernetes api server and ingress DNS names can be used for managed
DNS names. This is either the shoot domain as subdomain of the default domain
configured for the gardener installation, or a dedicated domain with dedicated
access credentials configured for a dedicated shoot via the shoot manifest.

Alternatively, you can specify `DNSProviders` and its credentials
`Secret` directly in the shoot, if this feature is enabled.
By default, `DNSProvider` replication is disabled, but it can be enabled globally in the `ControllerDeployment`
or for a shoot cluster in the shoot manifest (details see further below). 

```yaml
apiVersion: operator.gardener.cloud/v1alpha1
kind: Extension
metadata:
  name: extension-shoot-dns-service
spec:
  extension:
    values:
      dnsProviderReplication:
        enabled: true
```

### Shoot Feature Gate

If the shoot DNS feature is not globally enabled by default (depends on the 
extension registration on the garden cluster), it must be enabled per shoot.

To enable the feature for a shoot, the shoot manifest must explicitly add the
`shoot-dns-service` extension.

```yaml
...
spec:
  extensions:
    - type: shoot-dns-service
...
```

#### Enable/disable DNS provider replication for a shoot

The DNSProvider` replication feature enablement can be overwritten in the
shoot manifest, e.g.

```yaml
Kind: Shoot
...
spec:
  extensions:
    - type: shoot-dns-service
      providerConfig:
        apiVersion: service.dns.extensions.gardener.cloud/v1alpha1
        kind: DNSConfig
        dnsProviderReplication:
          enabled: true
          #namespaceRestrictionEnabled: true 
...
```

Replicated providers can additionally be restricted to their own namespace via `dnsProviderReplication.namespaceRestrictionEnabled` (next-generation controller only).
See [Restricting replicated providers to their own namespace](../usage/dns_providers.md#restricting-replicated-providers-to-their-own-namespace).
