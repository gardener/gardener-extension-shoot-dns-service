// SPDX-FileCopyrightText: Contributors to the Gardener project
//
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	dnsman2apisconfig "github.com/gardener/external-dns-management/pkg/dnsman2/apis/config"
	healthcheckconfigv1alpha1 "github.com/gardener/gardener/extensions/pkg/apis/config/v1alpha1"
	"github.com/gardener/gardener/extensions/pkg/controller/cmd"
	extensionshealthcheckcontroller "github.com/gardener/gardener/extensions/pkg/controller/healthcheck"
	extensionsheartbeatcontroller "github.com/gardener/gardener/extensions/pkg/controller/heartbeat"
	"github.com/spf13/pflag"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	admissioncmd "github.com/gardener/gardener-extension-shoot-dns-service/pkg/admission/cmd"
	"github.com/gardener/gardener-extension-shoot-dns-service/pkg/controller/config"
	"github.com/gardener/gardener-extension-shoot-dns-service/pkg/controller/healthcheck"
	"github.com/gardener/gardener-extension-shoot-dns-service/pkg/controller/lifecycle"
)

// DNSServiceOptions holds options related to the dns service.
type DNSServiceOptions struct {
	SeedID                                  string
	DNSClass                                string
	ManageDNSProviders                      bool
	ReplicateDNSProviders                   bool
	RemoteDefaultDomainSecret               string
	DefaultExternalProviderEntriesQuota     int32
	DefaultExternalProviderEntriesQuotaMax  int32
	GCPWorkloadIdentityOptions              admissioncmd.GCPWorkloadIdentityOptions
	GCPOptions                              GCPOptions
	OpenStackDesignateOptions               OpenStackDesignateOptions
	GDCOptions                              GDCOptions
	NextGenerationControllerZoneNameservers []string
	UseNextGenerationController             bool
	DisableProviderTypes                    string
	config                                  *DNSServiceConfig
}

// GCPOptions are options that specify allowed token URLs for GCP service account credentials.
type GCPOptions struct {
	// AllowedTokenURLs are the allowed token URLs for the `token_uri` field of the service account JSON.
	AllowedTokenURLs []string
}

// OpenStackDesignateOptions are options that specify allowed auth URLs for openstack designate providers.
type OpenStackDesignateOptions struct {
	// AllowedAuthURLs are the allowed auth URLs.
	AllowedAuthURLs []string
}

// GDCOptions are options that specify allowed URLs for GDC providers.
type GDCOptions struct {
	// AllowedTokenURIs are the allowed token URIs.
	AllowedTokenURIs []string
	// AllowedOrgClusterURLs are the allowed org cluster URLs on GDC.
	AllowedOrgClusterURLs []string
}

// HealthOptions holds options for health checks.
type HealthOptions struct {
	HealthCheckSyncPeriod time.Duration
	config                *HealthConfig
}

// AddFlags implements Flagger.AddFlags.
func (o *DNSServiceOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&o.SeedID, "seed-id", "", "ID of the current cluster")
	fs.StringVar(&o.DNSClass, "dns-class", "garden", "DNS class used to filter DNS source resources in shoot clusters")
	fs.BoolVar(&o.ManageDNSProviders, "manage-dns-providers", false, "enables management of DNSProviders in control plane (must only be enable if Gardenlet has disabled it)")
	fs.BoolVar(&o.ReplicateDNSProviders, "replicate-dns-providers", false, "enables replication of DNSProviders from shoot cluster to seed cluster")
	fs.StringVar(&o.RemoteDefaultDomainSecret, "remote-default-domain-secret", "", "secret name for default 'external' DNSProvider DNS class used to filter DNS source resources in shoot clusters")
	fs.Int32Var(&o.DefaultExternalProviderEntriesQuota, "default-external-provider-entries-quota", 0,
		"DNS entries quota for the 'external' provider when using the default domain (0 = unlimited). "+
			"Shoots can override this via annotation within limits set by --default-external-provider-entries-quota-max")
	fs.Int32Var(&o.DefaultExternalProviderEntriesQuotaMax, "default-external-provider-entries-quota-max", 0,
		"maximum allowed quota when shoots override via annotation 'service.dns.extensions.gardener.cloud/default-external-provider-entries-quota'. "+
			"0 means the default quota is also the maximum (default). Prevents accidentally setting unreasonably high quotas.")
	fs.StringSliceVar(&o.NextGenerationControllerZoneNameservers, "nextgen-zone-to-nameserver", nil, "static mapping from zone to nameserver (for testing), can be specified multiple times, e.g. --nextgen-zone-to-nameserver=example.com=ns1.example.com --nextgen-zone-to-nameserver=example.org=ns1.example.org")
	fs.BoolVar(&o.UseNextGenerationController, "use-next-generation-controller", false, "enables deployment of the next-generation controller for all shoots (can still be disabled per shoot via extension providerConfig `useNextGenerationController: false`)")
	fs.StringVar(&o.DisableProviderTypes, "disable-provider-types", "", "comma separated list of provider types to disable")
	o.GCPWorkloadIdentityOptions.AddFlags(fs)
	o.GCPOptions.AddFlags(fs)
	o.OpenStackDesignateOptions.AddFlags(fs)
	o.GDCOptions.AddFlags(fs)
}

// AddFlags implements Flagger.AddFlags.
func (w *GCPOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringSliceVar(
		&w.AllowedTokenURLs,
		"gcp-allowed-token-url",
		nil,
		"Token URL that is allowed to be configured as `token_uri` in GCP service account credentials. Can be set multiple times.",
	)
}

// AddFlags implements Flagger.AddFlags.
func (w *OpenStackDesignateOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringSliceVar(
		&w.AllowedAuthURLs,
		"openstack-designate-allowed-auth-url",
		nil,
		"Auth URL that is allowed to be configured in OpenStack Designate credentials. Can be set multiple times.",
	)
}

// AddFlags implements Flagger.AddFlags.
func (w *GDCOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringSliceVar(
		&w.AllowedTokenURIs,
		"gdc-allowed-token-uri",
		nil,
		"Token URI that is allowed to be configured in GDC service account. Can be set multiple times.",
	)
	fs.StringSliceVar(
		&w.AllowedOrgClusterURLs,
		"gdc-allowed-org-cluster-url",
		nil,
		"Org cluster URL on GDC that is allowed to be configured in GDC service account. Can be set multiple times.",
	)
}

// AddFlags implements Flagger.AddFlags.
func (o *HealthOptions) AddFlags(fs *pflag.FlagSet) {
	fs.DurationVar(&o.HealthCheckSyncPeriod, "healthcheck-sync-period", time.Second*30, "sync period for the health check controller")
}

// Complete implements Completer.Complete.
func (o *DNSServiceOptions) Complete() error {
	var remoteDefaultDomainSecret *types.NamespacedName
	if o.RemoteDefaultDomainSecret != "" {
		parts := strings.Split(o.RemoteDefaultDomainSecret, "/")
		if len(parts) != 2 {
			return fmt.Errorf("invalid format for remote-default-domain-secret: %s (expected '<namespace>/<name>')", o.RemoteDefaultDomainSecret)
		}
		remoteDefaultDomainSecret = &types.NamespacedName{
			Namespace: parts[0],
			Name:      parts[1],
		}
	}

	gcpGCPWorkloadIdentityConfig, err := dnsman2apisconfig.NewInternalGCPWorkloadIdentityConfig(dnsman2apisconfig.GCPWorkloadIdentityConfig{
		AllowedTokenURLs: o.GCPWorkloadIdentityOptions.AllowedTokenURLs,
		AllowedServiceAccountImpersonationURLRegExps: o.GCPWorkloadIdentityOptions.AllowedServiceAccountImpersonationURLRegExps,
	})
	if err != nil {
		return err
	}

	// fail fast here, as the next-generation dns-controller-manager would refuse to start for every shoot otherwise
	if err := validateOriginURLs("gcp-allowed-token-url", o.GCPOptions.AllowedTokenURLs); err != nil {
		return err
	}
	if err := validateOriginURLs("openstack-designate-allowed-auth-url", o.OpenStackDesignateOptions.AllowedAuthURLs); err != nil {
		return err
	}
	if err := validateOriginURLs("gdc-allowed-token-uri", o.GDCOptions.AllowedTokenURIs, "https"); err != nil {
		return err
	}
	if err := validateOriginURLs("gdc-allowed-org-cluster-url", o.GDCOptions.AllowedOrgClusterURLs, "https"); err != nil {
		return err
	}

	zoneNameservers := make(map[string]string)
	for _, mapping := range o.NextGenerationControllerZoneNameservers {
		parts := strings.Split(mapping, "=")
		if len(parts) != 2 {
			return fmt.Errorf("invalid format for nextgen-zone-to-nameserver: %s (expected '<zone>=<nameserver>')", mapping)
		}
		if parts[0] == "" || parts[1] == "" {
			return fmt.Errorf("zone or nameserver cannot be empty in nextgen-zone-to-nameserver mapping: %s", mapping)
		}
		zoneNameservers[parts[0]] = parts[1]
	}

	o.config = &DNSServiceConfig{
		SeedID:                                  o.SeedID,
		DNSClass:                                o.DNSClass,
		ManageDNSProviders:                      o.ManageDNSProviders,
		ReplicateDNSProviders:                   o.ReplicateDNSProviders,
		RemoteDefaultDomainSecret:               remoteDefaultDomainSecret,
		DefaultExternalProviderEntriesQuota:     o.DefaultExternalProviderEntriesQuota,
		DefaultExternalProviderEntriesQuotaMax:  o.DefaultExternalProviderEntriesQuotaMax,
		InternalGCPWorkloadIdentityConfig:       *gcpGCPWorkloadIdentityConfig,
		GCPOptions:                              o.GCPOptions,
		OpenStackDesignateOptions:               o.OpenStackDesignateOptions,
		GDCOptions:                              o.GDCOptions,
		NextGenerationControllerZoneNameservers: zoneNameservers,
		UseNextGenerationController:             o.UseNextGenerationController,
		DisableProviderTypes:                    slices.DeleteFunc(strings.Split(o.DisableProviderTypes, ","), func(s string) bool { return s == "" }),
	}
	return nil
}

// validateOriginURLs mirrors the check of the next-generation dns-controller-manager (external-dns-management cmd/nextgen/app).
func validateOriginURLs(name string, urls []string, schemes ...string) error {
	for _, u := range urls {
		parsed, err := url.Parse(u)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return fmt.Errorf("invalid %s %q: must be a full origin URL (scheme://host[:port])", name, u)
		}
		if len(schemes) > 0 && !slices.Contains(schemes, parsed.Scheme) {
			return fmt.Errorf("invalid %s %q: scheme must be one of %v", name, u, schemes)
		}
	}
	return nil
}

// Complete implements Completer.Complete.
func (o *HealthOptions) Complete() error {
	o.config = &HealthConfig{HealthCheckSyncPeriod: metav1.Duration{Duration: o.HealthCheckSyncPeriod}}
	return nil
}

// Completed returns the decoded CertificatesServiceConfiguration instance. Only call this if `Complete` was successful.
func (o *DNSServiceOptions) Completed() *DNSServiceConfig {
	return o.config
}

// Completed returns the completed HealthOptions. Only call this if `Complete` was successful.
func (o *HealthOptions) Completed() *HealthConfig {
	return o.config
}

// DNSServiceConfig contains configuration information about the dns service.
type DNSServiceConfig struct {
	SeedID                                  string
	DNSClass                                string
	ManageDNSProviders                      bool
	ReplicateDNSProviders                   bool
	RemoteDefaultDomainSecret               *types.NamespacedName
	DefaultExternalProviderEntriesQuota     int32
	DefaultExternalProviderEntriesQuotaMax  int32
	InternalGCPWorkloadIdentityConfig       dnsman2apisconfig.InternalGCPWorkloadIdentityConfig
	GCPOptions                              GCPOptions
	OpenStackDesignateOptions               OpenStackDesignateOptions
	GDCOptions                              GDCOptions
	NextGenerationControllerZoneNameservers map[string]string
	UseNextGenerationController             bool
	DisableProviderTypes                    []string
}

// Apply applies the DNSServiceOptions to the passed ControllerOptions instance.
func (c *DNSServiceConfig) Apply(cfg *config.DNSServiceConfig) {
	cfg.SeedID = c.SeedID
	cfg.DNSClass = c.DNSClass
	cfg.ReplicateDNSProviders = c.ReplicateDNSProviders
	cfg.ManageDNSProviders = c.ManageDNSProviders
	cfg.RemoteDefaultDomainSecret = c.RemoteDefaultDomainSecret
	cfg.DefaultExternalProviderEntriesQuota = c.DefaultExternalProviderEntriesQuota
	cfg.DefaultExternalProviderEntriesQuotaMax = c.DefaultExternalProviderEntriesQuotaMax
	cfg.InternalGCPWorkloadIdentityConfig = c.InternalGCPWorkloadIdentityConfig
	cfg.ProviderConfig = config.ProviderConfig{
		GCPOptions: config.GCPOptions{
			AllowedTokenURLs: c.GCPOptions.AllowedTokenURLs,
		},
		OpenStackDesignateOptions: config.OpenStackDesignateOptions{
			AllowedAuthURLs: c.OpenStackDesignateOptions.AllowedAuthURLs,
		},
		GDCOptions: config.GDCOptions{
			AllowedOrgClusterURLs: c.GDCOptions.AllowedOrgClusterURLs,
			AllowedTokenURIs:      c.GDCOptions.AllowedTokenURIs,
		},
	}
	cfg.NextGenerationControllerZoneNameservers = c.NextGenerationControllerZoneNameservers
	cfg.UseNextGenerationController = c.UseNextGenerationController
	cfg.DisableProviderTypes = c.DisableProviderTypes
}

// HealthConfig contains configuration information about the health check controller.
type HealthConfig struct {
	HealthCheckSyncPeriod metav1.Duration
}

// ApplyHealthCheckConfig applies the `HealthConfig` to the passed health configurtaion.
func (c *HealthConfig) ApplyHealthCheckConfig(config *healthcheckconfigv1alpha1.HealthCheckConfig) {
	config.SyncPeriod = c.HealthCheckSyncPeriod
}

// ControllerSwitches are the cmd.ControllerSwitches for the provider controllers.
func ControllerSwitches() *cmd.SwitchOptions {
	return cmd.NewSwitchOptions(
		cmd.Switch(lifecycle.Name, lifecycle.AddToManager),
		cmd.Switch(extensionshealthcheckcontroller.ControllerName, healthcheck.RegisterHealthChecks),
		cmd.Switch(extensionsheartbeatcontroller.ControllerName, extensionsheartbeatcontroller.AddToManager),
	)
}
