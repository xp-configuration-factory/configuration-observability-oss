package main

import (
	"encoding/json"
	"fmt"

	"k8s.io/utils/ptr"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

const (
	compositionPath = "apis/oss/composition.yaml"
	xrdPath         = "apis/oss/definition.yaml"
	xrOssPath       = "examples/xr-oss.yaml"
	ossPath         = "examples/oss.yaml"
)

// expectationTests returns one CompositionTest per expected composed resource, in the order of names. Every
// composed resource is named <prefix>-<parameters.id of the XR>.
func expectationTests(xrPath, id string, names []string) []metav1alpha1.CompositionTest {
	asserts := []any{
		podMonitor(id, "podmonitorcrossplanerbacmanager", "podMonitorCrossplaneRbacManager", "crossplane-rbac-manager", "crossplane-rbac-manager", "metrics"),
		podMonitor(id, "podmonitorcrossplane", "podMonitorCrossplane", "crossplane", "crossplane", "metrics"),
		podMonitor(id, "podmonitorcrossplaneproviders", "podMonitorCrossplaneProviders", "crossplane-providers", "crossplane-providers", "http-prom"),
		prometheusRelease(id),
		usage(id, "podMonitorCrossplaneRbacManager", "usageprometheusbypodmonitorcrossplanerbacmanager"),
		usage(id, "podMonitorCrossplane", "usageprometheusbypodmonitorcrossplane"),
		usage(id, "podMonitorCrossplaneProviders", "usageprometheusbypodmonitorproviders"),
	}
	if len(names) != len(asserts) {
		panic(fmt.Sprintf("%d test names for %d expectations", len(names), len(asserts)))
	}
	tests := make([]metav1alpha1.CompositionTest, 0, len(asserts))
	for i, a := range asserts {
		tests = append(tests, compositionTest(names[i], xrPath, a))
	}
	return tests
}

// meta is the metadata of a composed resource: its name, which Crossplane sets from the composition resource
// name, and that annotation.
func meta(name string, labels map[string]string) *metav1.ObjectMeta {
	m := &metav1.ObjectMeta{
		Name:        ptr.To(name),
		Annotations: &map[string]string{"crossplane.io/composition-resource-name": name},
	}
	if labels != nil {
		m.Labels = &labels
	}
	return m
}

func podMonitor(id, prefix, typeLabel, monitorName, appLabel, port string) kubernetesv1alpha1.Object {
	manifest := map[string]any{
		"apiVersion": "monitoring.coreos.com/v1",
		"kind":       "PodMonitor",
		"metadata": map[string]any{
			"name":      monitorName,
			"namespace": "operators",
		},
		"spec": map[string]any{
			"namespaceSelector": map[string]any{"matchNames": []any{"crossplane-system", "upbound-system"}},
			"podMetricsEndpoints": []any{
				map[string]any{"port": port},
			},
			"selector": map[string]any{"matchLabels": map[string]any{"app": appLabel}},
		},
	}
	return kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Metadata:   meta(prefix+"-"+id, map[string]string{"type": typeLabel}),
		Spec: &kubernetesv1alpha1.ObjectSpec{
			// The KCL model defaults the test relied on: managementPolicies ["*"] and watch false.
			ManagementPolicies: &[]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem{kubernetesv1alpha1.ObjectSpecManagementPoliciesItemObjectSpecManagementPoliciesItem},
			Watch:              ptr.To(false),
			ForProvider:        &kubernetesv1alpha1.ObjectSpecForProvider{Manifest: &manifest},
		},
	}
}

func prometheusRelease(id string) helmv1beta1.Release {
	name := "releaseprometheus-" + id
	m := meta(name, nil)
	(*m.Annotations)["crossplane.io/external-name"] = "oss"
	values := helmv1beta1.ReleaseSpecForProviderValues{
		"prometheus": map[string]any{"prometheusSpec": map[string]any{
			"podMonitorSelectorNilUsesHelmValues":     false,
			"probeSelectorNilUsesHelmValues":          false,
			"ruleSelectorNilUsesHelmValues":           false,
			"serviceMonitorSelectorNilUsesHelmValues": false,
		}},
	}
	return helmv1beta1.Release{
		APIVersion: ptr.To(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
		Kind:       ptr.To(helmv1beta1.ReleaseKindRelease),
		Metadata:   m,
		Spec: &helmv1beta1.ReleaseSpec{
			// The KCL model default the test relied on: managementPolicies ["*"].
			ManagementPolicies: &[]helmv1beta1.ReleaseSpecManagementPoliciesItem{helmv1beta1.ReleaseSpecManagementPoliciesItemReleaseSpecManagementPoliciesItem},
			ForProvider: &helmv1beta1.ReleaseSpecForProvider{
				Chart: &helmv1beta1.ReleaseSpecForProviderChart{
					Name:       ptr.To("kube-prometheus-stack"),
					Repository: ptr.To("https://prometheus-community.github.io/helm-charts"),
					Version:    ptr.To("79.1.1"),
				},
				Namespace: ptr.To("operators"),
				Wait:      ptr.To(false),
				Values:    &values,
			},
			RollbackLimit: ptr.To(int32(10)),
		},
	}
}

// usage has no typed model: protection.crossplane.io/v1beta1 Usage is not in the project's dependencies.
func usage(id, typeLabel, prefix string) map[string]any {
	name := prefix + "-" + id
	return map[string]any{
		"apiVersion": "protection.crossplane.io/v1beta1",
		"kind":       "Usage",
		"metadata": map[string]any{
			"name":        name,
			"annotations": map[string]any{"crossplane.io/composition-resource-name": name},
		},
		"spec": map[string]any{
			"by": map[string]any{
				"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
				"kind":       "Object",
				"resourceSelector": map[string]any{
					"matchControllerRef": true,
					"matchLabels":        map[string]any{"type": typeLabel},
				},
			},
			"of": map[string]any{
				"apiVersion": "helm.m.crossplane.io/v1beta1",
				"kind":       "Release",
				"resourceSelector": map[string]any{
					"matchControllerRef": true,
				},
			},
		},
	}
}

func compositionTest(name, xrPath string, assert any) metav1alpha1.CompositionTest {
	asserts := resourcesToItems[metav1alpha1.CompositionTestSpecAssertResourcesItem](assert)
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources: &asserts,
			CompositionPath: ptr.To(compositionPath),
			XrPath:          ptr.To(xrPath),
			XrdPath:         ptr.To(xrdPath),
			TimeoutSeconds:  ptr.To(120),
			Validate:        ptr.To(false),
		},
	}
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
			panic(fmt.Sprintf("converting item: %v", err))
		}
		items = append(items, item)
	}
	return items
}
