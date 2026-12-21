// SPDX-FileCopyrightText: Contributors to the Gardener project
//
// SPDX-License-Identifier: Apache-2.0

package garden

import (
	"context"
	"fmt"
	"time"

	dnsv1alpha1 "github.com/gardener/external-dns-management/pkg/apis/dns/v1alpha1"
	gardencorev1beta1 "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	v1beta1constants "github.com/gardener/gardener/pkg/apis/core/v1beta1/constants"
	operatorv1alpha1 "github.com/gardener/gardener/pkg/apis/operator/v1alpha1"
	"github.com/gardener/gardener/pkg/client/kubernetes"
	operatorclient "github.com/gardener/gardener/pkg/operator/client"
	"github.com/gardener/gardener/test/utils/access"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

var _ = Describe("Shoot-DNS-Service Tests", func() {
	var (
		operatorExtension = &operatorv1alpha1.Extension{ObjectMeta: metav1.ObjectMeta{Name: "extension-shoot-dns-service"}}

		rawExtension = &runtime.RawExtension{
			Raw: []byte(`{
  "apiVersion": "service.dns.extensions.gardener.cloud/v1alpha1",
  "kind": "DNSConfig",
  "dnsProviderReplication": {
	"enabled": true
  },
  "syncProvidersFromShootSpecDNS": true
}`),
		}
		rawExtensionNextGen = &runtime.RawExtension{
			Raw: []byte(`{
  "apiVersion": "service.dns.extensions.gardener.cloud/v1alpha1",
  "kind": "DNSConfig",
  "dnsProviderReplication": {
	"enabled": true
  },
  "syncProvidersFromShootSpecDNS": true,
  "useNextGenerationController": true
}`),
		}

		createDelete = func(name string, providerConfig *runtime.RawExtension, subdomain string) {
			ctx, cancel := context.WithTimeout(parentCtx, 15*time.Minute)
			defer cancel()

			By("Get Virtual Garden Client")
			gardenClientSet, err := kubernetes.NewClientFromSecret(ctx, runtimeClient, v1beta1constants.GardenNamespace, "gardener",
				kubernetes.WithDisabledCachedClient(),
				kubernetes.WithClientOptions(client.Options{Scheme: operatorclient.VirtualScheme}),
			)
			Expect(err).NotTo(HaveOccurred())

			By("Create workerless shoot")
			shoot := &gardencorev1beta1.Shoot{
				ObjectMeta: metav1.ObjectMeta{
					Name:      name,
					Namespace: "garden-local",
				},
			}
			_, err = controllerutil.CreateOrUpdate(ctx, gardenClientSet.Client(), shoot, func() error {
				shoot.Spec.CloudProfile = &gardencorev1beta1.CloudProfileReference{
					Name: "local",
				}
				shoot.Spec.Region = "local"
				shoot.Spec.Provider = gardencorev1beta1.Provider{
					Type: "local",
				}
				shoot.Spec.Extensions = []gardencorev1beta1.Extension{
					{
						Type:           "shoot-dns-service",
						ProviderConfig: providerConfig,
					},
				}
				if shoot.Annotations != nil {
					delete(shoot.Annotations, "service.dns.extensions.gardener.cloud/default-external-provider-entries-quota")
				}
				return nil
			})
			Expect(err).NotTo(HaveOccurred())

			By("Wait for Shoot to be in 'Processing' state >= 70%")
			waitForShootReconciliationToBeProcessing(ctx, gardenClientSet.Client(), shoot, 70)

			By("Wait for Shoot to be 'Ready'")
			waitForShootToBeReconciled(ctx, gardenClientSet.Client(), shoot)

			By("Check Operator Extension status")
			waitForOperatorExtensionToBeReconciled(ctx, operatorExtension)

			By("Check `external` DNSProvider has been successfully reconciled")
			providerKey := client.ObjectKey{Namespace: fmt.Sprintf("shoot--local--%s", name), Name: "external"}
			waitForExternalProviderReady(ctx, runtimeClient, name, providerKey, 10)

			By("Check overwrite entries quota fails if quota > max quota")
			checkOverwriteEntriesQuota(ctx, shoot, gardenClientSet.Client(), providerKey, 16, false)

			By("Check overwrite entries quota (allowed)")
			checkOverwriteEntriesQuota(ctx, shoot, gardenClientSet.Client(), providerKey, 15, true)

			By("Check CRDs with no-cleanup label on shoot cluster")
			crdList := apiextensionsv1.CustomResourceDefinitionList{}
			shootClient, err := access.CreateShootClientFromAdminKubeconfig(ctx, gardenClientSet, shoot)
			Expect(err).NotTo(HaveOccurred())
			Expect(dnsv1alpha1.AddToScheme(shootClient.Client().Scheme())).To(Succeed())

			Eventually(func(g Gomega) {
				g.Expect(shootClient.Client().List(ctx, &crdList)).To(Succeed())
				var foundDNSEntryCRD, foundDNSProviderCRD, foundDNSAnnotationCRD bool
				for _, crd := range crdList.Items {
					if crd.Name == "dnsentries.dns.gardener.cloud" {
						foundDNSEntryCRD = true
						g.Expect(crd.Labels["shoot.gardener.cloud/no-cleanup"]).To(Equal("true"), "CRD dnsentries.dns.gardener.cloud should have label shoot.gardener.cloud/no-cleanup=true")
					}
					if crd.Name == "dnsproviders.dns.gardener.cloud" {
						foundDNSProviderCRD = true
						g.Expect(crd.Labels["shoot.gardener.cloud/no-cleanup"]).To(Equal("true"), "CRD dnsproviders.dns.gardener.cloud should have label shoot.gardener.cloud/no-cleanup=true")
					}
					if crd.Name == "dnsannotations.dns.gardener.cloud" {
						foundDNSAnnotationCRD = true
						g.Expect(crd.Labels["shoot.gardener.cloud/no-cleanup"]).To(Equal("true"), "CRD dnsannotations.dns.gardener.cloud should have label shoot.gardener.cloud/no-cleanup=true")
					}
				}
				g.Expect(foundDNSEntryCRD).To(BeTrue(), "CRD dnsentries.dns.gardener.cloud not found on shoot cluster")
				g.Expect(foundDNSProviderCRD).To(BeTrue(), "CRD dnsproviders.dns.gardener.cloud not found on shoot cluster")
				g.Expect(foundDNSAnnotationCRD).To(BeTrue(), "CRD dnsannotations.dns.gardener.cloud not found on shoot cluster")
			})

			By("Check DNS provider replication")
			secret := &corev1.Secret{
				Namespace: "knot-dns",
				Name:      "knot-dns-secret",
			}
			Expect(runtimeClient.Get(ctx, client.ObjectKeyFromObject(secret), secret)).To(Succeed())
			providerSecret := &corev1.Secret{
				Namespace: "default",
				Name:      "knot-dns-secret",
			}
			_, err = controllerutil.CreateOrUpdate(ctx, shootClient.Client(), providerSecret, func() error {
				providerSecret.Data = secret.Data
				providerSecret.Type = secret.Type
				return nil
			})
			Expect(err).NotTo(HaveOccurred())

			Eventually(func() error {
				return shootClient.Client().List(ctx, &dnsv1alpha1.DNSProviderList{})
			}).To(Succeed())

			provider := &dnsv1alpha1.DNSProvider{
				Namespace: "default",
				Name:      "knot-dns",
			}
			_, err = controllerutil.CreateOrUpdate(ctx, shootClient.Client(), provider, func() error {
				if provider.Annotations == nil {
					provider.Annotations = map[string]string{}
				}
				provider.Annotations["dns.gardener.cloud/class"] = "garden"
				provider.Spec.Type = "rfc2136"
				provider.Spec.SecretRef = &corev1.SecretReference{
					Name: "knot-dns-secret",
				}
				return nil
			})
			Expect(err).NotTo(HaveOccurred())

			By("Check shoot DNSProvider has been successfully reconciled")
			waitForClientProviderReady(ctx, shootClient.Client(), provider, "shoot-dns-e2e-test.kind")

			By("Check shoot DNSProvider with disabled provider type is not becoming ready")
			provider2, err := createPowerDNSProvider(ctx, shootClient.Client())
			Expect(err).NotTo(HaveOccurred())

			if subdomain == "nextgen" {
				waitForClientProviderInvalid(ctx, shootClient.Client(), provider2, "provider type \"powerdns\" not found in registry")
			} else {
				waitForClientProviderNoStatus(ctx, shootClient.Client(), provider2)
			}

			if subdomain == "nextgen" {
				By("Check shoot Openstack DNSProvider with not allowed auth URLs is not becoming ready")
				provider3, err := createOpenstackDesignateProvider(ctx, shootClient.Client())
				Expect(err).NotTo(HaveOccurred())
				waitForClientProviderInvalid(ctx, shootClient.Client(), provider3, `validation failed for property OS_AUTH_URL with value "https://identity.other-example.com/v3/": URL "https://identity.other-example.com/v3/" is not in the configured allow list`)

				By("Check shoot Google CloudDNS DNSProvider with not allowed token URL is not becoming ready")
				provider4, err := createGoogleCloudDNSProvider(ctx, shootClient.Client())
				Expect(err).NotTo(HaveOccurred())
				waitForClientProviderInvalid(ctx, shootClient.Client(), provider4, `'serviceaccount.json' field 'token_uri' is not an allowed value, must be one of ["https://oauth2.example.com/token"]`)
			}

			By("Create shoot DNS entry")
			dnsEntry := &dnsv1alpha1.DNSEntry{
				Namespace: "default",
				Name:      "shoot-dns-entry",
			}
			_, err = controllerutil.CreateOrUpdate(ctx, shootClient.Client(), dnsEntry, func() error {
				if dnsEntry.Annotations == nil {
					dnsEntry.Annotations = map[string]string{}
				}
				dnsEntry.Annotations["dns.gardener.cloud/class"] = "garden"
				dnsEntry.Spec.DNSName = fmt.Sprintf("%s.shoot-dns-e2e-test.kind", subdomain)
				dnsEntry.Spec.Targets = []string{"1.2.3.4"}
				return nil
			})
			Expect(err).NotTo(HaveOccurred())

			By("Check shoot DNS entry")
			waitForShootDNSEntryReady(ctx, shootClient.Client(), dnsEntry)

			By("Delete Shoot")
			deleteShoot(ctx, gardenClientSet.Client(), shoot)

			By("Wait for Shoot deletion")
			waitForShootToBeDeleted(ctx, gardenClientSet.Client(), shoot)
		}
	)

	It("Create, Delete", Label("simple"), func() {
		createDelete("local-wl", rawExtension, "legacy")
	})

	It("Create, Delete (NextGeneration)", Label("simple"), func() {
		createDelete("local-wl-ng", rawExtensionNextGen, "nextgen")
	})
})

func createClientSecret(ctx context.Context, c client.Client, input *corev1.Secret) error {
	secret := &corev1.Secret{
		Name:      input.Name,
		Namespace: input.Namespace,
	}
	_, err := controllerutil.CreateOrUpdate(ctx, c, secret, func() error {
		secret.Data = input.Data
		return nil
	})
	return err
}

func createClientProvider(ctx context.Context, c client.Client, input *dnsv1alpha1.DNSProvider) error {
	provider := &dnsv1alpha1.DNSProvider{
		Name:      input.Name,
		Namespace: input.Namespace,
	}
	_, err := controllerutil.CreateOrUpdate(ctx, c, provider, func() error {
		if provider.Annotations == nil {
			provider.Annotations = map[string]string{}
		}
		for k, v := range input.Annotations {
			provider.Annotations[k] = v
		}
		provider.Spec.Type = input.Spec.Type
		provider.Spec.SecretRef = input.Spec.SecretRef
		return nil
	})
	return err
}

func createPowerDNSProvider(ctx context.Context, c client.Client) (*dnsv1alpha1.DNSProvider, error) {
	secret := &corev1.Secret{
		Namespace: "default",
		Name:      "powerdns-secret",
		Data: map[string][]byte{
			"apiKey": []byte("aaaaaaaaabbbbbbbbccccc"),
			"server": []byte("https://my-powerdns-server.com"),
		},
	}
	if err := createClientSecret(ctx, c, secret); err != nil {
		return nil, err
	}
	provider := &dnsv1alpha1.DNSProvider{
		Namespace:   "default",
		Name:        "powerdns",
		Annotations: map[string]string{"dns.gardener.cloud/class": "garden"},
		Spec: dnsv1alpha1.DNSProviderSpec{
			Type: "powerdns",
			SecretRef: &corev1.SecretReference{
				Name: secret.Name,
			},
		},
	}
	if err := createClientProvider(ctx, c, provider); err != nil {
		return nil, err
	}
	return provider, nil
}

func createOpenstackDesignateProvider(ctx context.Context, c client.Client) (*dnsv1alpha1.DNSProvider, error) {
	secret := &corev1.Secret{
		Namespace: "default",
		Name:      "openstack-secret",
		Data: map[string][]byte{
			"OS_AUTH_URL":                      []byte("https://identity.other-example.com/v3/"), // not in allowed URL list
			"OS_REGION_NAME":                   []byte("myregion"),
			"OS_APPLICATION_CREDENTIAL_ID":     []byte("12345678"),
			"OS_APPLICATION_CREDENTIAL_SECRET": []byte("mysecret"),
			"OS_DOMAIN_NAME":                   []byte("mydomain"),
			"OS_PROJECT_NAME":                  []byte("myproject"),
		},
	}
	if err := createClientSecret(ctx, c, secret); err != nil {
		return nil, err
	}
	provider := &dnsv1alpha1.DNSProvider{
		Namespace:   "default",
		Name:        "openstack",
		Annotations: map[string]string{"dns.gardener.cloud/class": "garden"},
		Spec: dnsv1alpha1.DNSProviderSpec{
			Type: "openstack-designate",
			SecretRef: &corev1.SecretReference{
				Name: secret.Name,
			},
		},
	}
	if err := createClientProvider(ctx, c, provider); err != nil {
		return nil, err
	}
	return provider, nil
}

func createGoogleCloudDNSProvider(ctx context.Context, c client.Client) (*dnsv1alpha1.DNSProvider, error) {
	secret := &corev1.Secret{
		Namespace: "default",
		Name:      "google-clouddns-secret",
		Data: map[string][]byte{
			// token_uri is a default Google endpoint, but not in the configured allow list
			"serviceaccount.json": []byte(`{"type": "service_account", "project_id": "my-project-123", "token_uri": "https://oauth2.googleapis.com/token"}`),
		},
	}
	if err := createClientSecret(ctx, c, secret); err != nil {
		return nil, err
	}
	provider := &dnsv1alpha1.DNSProvider{
		Namespace:   "default",
		Name:        "google-clouddns",
		Annotations: map[string]string{"dns.gardener.cloud/class": "garden"},
		Spec: dnsv1alpha1.DNSProviderSpec{
			Type: "google-clouddns",
			SecretRef: &corev1.SecretReference{
				Name: secret.Name,
			},
		},
	}
	if err := createClientProvider(ctx, c, provider); err != nil {
		return nil, err
	}
	return provider, nil
}
