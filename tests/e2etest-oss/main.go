// Package main generates the E2ETest for Oss: an Oss on an EKS cluster in an AWS network, waiting for Ready,
// then deleting everything. It reads no credential: the AWS ProviderConfig uses web identity.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

const (
	namespace = "default"
	clusterID = "uptest-observability-oss-cluster"
	region    = "us-west-1"
)

func main() {
	manifests := resourcesToItems[metav1alpha1.E2ETestSpecManifestsItem](
		// An Oss to test the observability stack.
		map[string]any{
			"apiVersion": "observe.platform.upbound.io/v1alpha1",
			"kind":       "Oss",
			"metadata":   map[string]any{"name": "uptest-observability", "namespace": namespace},
			"spec": map[string]any{"parameters": map[string]any{
				"id":                 clusterID,
				"operators":          map[string]any{"prometheus": map[string]any{"version": "79.1.1"}},
				"managementPolicies": []any{"*"},
			}},
		},
		// EKS cluster to test the observability stack on.
		map[string]any{
			"apiVersion": "aws.platform.upbound.io/v1alpha1",
			"kind":       "EKS",
			"metadata":   map[string]any{"name": "configuration-observability-oss-eks", "namespace": namespace},
			"spec": map[string]any{"parameters": map[string]any{
				"id":      clusterID,
				"region":  region,
				"version": "1.34",
				"nodes":   map[string]any{"count": 1, "instanceType": "t3.small"},
			}},
		},
	)
	initResources := resourcesToItems[metav1alpha1.E2ETestSpecInitResourcesItem](
		// Switches off the default policy, which activates every type: the Oss
		// becomes Ready only if this package's own policy activates all it
		// composes. The network and EKS packages ship theirs.
		map[string]any{
			"apiVersion": "apiextensions.crossplane.io/v1alpha1",
			"kind":       "ManagedResourceActivationPolicy",
			"metadata":   map[string]any{"name": "default"},
			"spec":       map[string]any{"activate": []any{""}},
		},
		// AWS EKS configuration.
		map[string]any{
			"apiVersion": "pkg.crossplane.io/v1",
			"kind":       "Configuration",
			"metadata":   map[string]any{"name": "configuration-aws-eks"},
			"spec":       map[string]any{"package": "xpkg.upbound.io/upbound/configuration-aws-eks:v2.4.0"},
		},
		// Provider manifest workaround for rbac readiness.
		map[string]any{
			"apiVersion": "pkg.crossplane.io/v1",
			"kind":       "Provider",
			"metadata":   map[string]any{"name": "upbound-provider-family-aws"},
			"spec":       map[string]any{"package": "xpkg.upbound.io/upbound/provider-family-aws:v2.11.0"},
		},
	)
	extraResources := resourcesToItems[metav1alpha1.E2ETestSpecExtraResourcesItem](
		// AWS ProviderConfig using Upbound web identity.
		map[string]any{
			"apiVersion": "aws.m.upbound.io/v1beta1",
			"kind":       "ProviderConfig",
			"metadata":   map[string]any{"name": "default", "namespace": namespace},
			"spec": map[string]any{"credentials": map[string]any{
				"source": "Upbound",
				"upbound": map[string]any{"webIdentity": map[string]any{
					"roleARN": "arn:aws:iam::609897127049:role/solutions-e2e-provider-aws",
				}},
			}},
		},
		// Not a manifest: up deletes manifests all at once, and in-cluster
		// controllers (public subnets) lose the AWS APIs with the network's
		// routes before they delete their volumes and load balancers. The
		// workflow deletes extraResources after everything else.
		map[string]any{
			"apiVersion": "aws.platform.upbound.io/v1alpha1",
			"kind":       "Network",
			"metadata":   map[string]any{"name": "configuration-observability-oss-network", "namespace": namespace},
			"spec": map[string]any{"parameters": map[string]any{
				"id":           clusterID,
				"region":       region,
				"vpcCidrBlock": "192.168.0.0/16",
				"subnets": []any{
					subnet("us-west-1b", "public", "192.168.0.0/18"),
					subnet("us-west-1c", "public", "192.168.64.0/18"),
					subnet("us-west-1b", "private", "192.168.128.0/18"),
					subnet("us-west-1c", "private", "192.168.192.0/18"),
				},
			}},
		},
	)
	test := metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("e2etest-compose-oss")},
		Spec: &metav1alpha1.E2ETestSpec{
			// The KCL model defaults the test relied on: both timeouts 600 and crossplane state Running.
			SetupTimeoutSeconds:   ptr.To(600),
			CleanupTimeoutSeconds: ptr.To(600),
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				State: ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelNone),
				},
				Version: ptr.To("2.5.0-up.2"),
			},
			DefaultConditions: &[]string{"Ready"}, // condition types, never expressions
			Manifests:         &manifests,
			InitResources:     &initResources,
			ExtraResources:    &extraResources,
			SkipDelete:        ptr.To(false),
			// 60 minutes for AWS infrastructure + observability stack deployment.
			TimeoutSeconds: ptr.To(3600),
		},
	}
	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func subnet(availabilityZone, kind, cidrBlock string) map[string]any {
	return map[string]any{"availabilityZone": availabilityZone, "type": kind, "cidrBlock": cidrBlock}
}

func resourcesToItems[T any](resources ...any) []T {
	items := make([]T, 0, len(resources))
	for _, r := range resources {
		var item T
		bs, err := json.Marshal(r)
		if err == nil {
			err = json.Unmarshal(bs, &item)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "converting item: %v\n", err)
			os.Exit(1)
		}
		items = append(items, item)
	}
	return items
}
