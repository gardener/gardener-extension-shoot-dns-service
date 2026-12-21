// SPDX-FileCopyrightText: Contributors to the Gardener project
//
// SPDX-License-Identifier: Apache-2.0

package cmd_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	. "github.com/gardener/gardener-extension-shoot-dns-service/pkg/cmd"
)

var _ = Describe("DNSServiceOptions", func() {
	DescribeTable("#Complete validates allow-list URLs",
		func(osAuthURLs, gdcTokenURIs, gdcOrgClusterURLs []string, errSubstring string) {
			o := &DNSServiceOptions{
				OpenStackDesignateOptions: OpenStackDesignateOptions{AllowedAuthURLs: osAuthURLs},
				GDCOptions:                GDCOptions{AllowedTokenURIs: gdcTokenURIs, AllowedOrgClusterURLs: gdcOrgClusterURLs},
			}
			err := o.Complete()
			if errSubstring == "" {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(MatchError(ContainSubstring(errSubstring)))
			}
		},
		Entry("empty lists", nil, nil, nil, ""),
		Entry("valid URLs", []string{"http://keystone:5000/v3"}, []string{"https://sts.example.com"}, []string{"https://org.example.com:443"}, ""),
		Entry("openstack URL without scheme", []string{"keystone.example.com"}, nil, nil, "invalid openstack-designate-allowed-auth-url"),
		Entry("gdc token URI without scheme", nil, []string{"sts.example.com/token"}, nil, "invalid gdc-allowed-token-uri"),
		Entry("gdc token URI with http", nil, []string{"http://sts.example.com"}, nil, "scheme must be one of [https]"),
		Entry("gdc org cluster URL with http", nil, nil, []string{"http://org.example.com"}, "invalid gdc-allowed-org-cluster-url"),
	)
})
