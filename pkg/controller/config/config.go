// SPDX-FileCopyrightText: Contributors to the Gardener project
//
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"github.com/gardener/external-dns-management/pkg/dnsman2/apis/config"
	"k8s.io/apimachinery/pkg/types"
)

// DNSService contains configuration for the lifecycle controller of the dns service.
var DNSService DNSServiceConfig

// DNSServiceConfig contains configuration for the dns service.
type DNSServiceConfig struct {
	SeedID                                  string
	DNSClass                                string
	RemoteDefaultDomainSecret               *types.NamespacedName
	ManageDNSProviders                      bool
	ReplicateDNSProviders                   bool
	DefaultExternalProviderEntriesQuota     int32
	DefaultExternalProviderEntriesQuotaMax  int32
	InternalGCPWorkloadIdentityConfig       config.InternalGCPWorkloadIdentityConfig
	ProviderConfig                          ProviderConfig
	NextGenerationControllerZoneNameservers map[string]string
	UseNextGenerationController             bool
	DisableProviderTypes                    []string
}

// ProviderConfig holds provider-specific options passed to the seed chart.
type ProviderConfig struct {
	GCPOptions                GCPOptions
	OpenStackDesignateOptions OpenStackDesignateOptions
	GDCOptions                GDCOptions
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
