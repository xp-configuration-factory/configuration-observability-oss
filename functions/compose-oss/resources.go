package main

import (
	"maps"
	"strings"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	kubernetesv1alpha1 "dev.upbound.io/models/io/crossplane/m/kubernetes/v1alpha1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

const (
	externalNameAnnKey = "crossplane.io/external-name"
	releaseExternal    = "oss"
	namespace          = "operators"
)

// The composition resource names this function emits, before the XR's id is
// appended.
const (
	podMonitorRBACManager = "podMonitorCrossplaneRbacManager"
	podMonitorCrossplane  = "podMonitorCrossplane"
	podMonitorProviders   = "podMonitorCrossplaneProviders"
	releasePrometheus     = "releasePrometheus"
	usageRBACManager      = "usagePrometheusByPodMonitorCrossplaneRbacManager"
	usageCrossplane       = "usagePrometheusByPodMonitorCrossplane"
	usageProviders        = "usagePrometheusByPodMonitorProviders"
)

// key is both the composition resource name and the metadata.name of the
// composed resource named name. Crossplane adds the composition-resource-name
// annotation from the desired resources' keys.
func (p *parameters) key(name string) resource.Name {
	return resource.Name(strings.ToLower(name) + "-" + strings.ToLower(p.id))
}

func (p *parameters) metadata(name string) *metav1.ObjectMeta {
	return &metav1.ObjectMeta{Name: ptr.To(string(p.key(name)))}
}

// resources returns every composed resource by composition resource name.
func resources(p *parameters) map[resource.Name]any {
	return map[resource.Name]any{
		p.key(podMonitorRBACManager): podMonitor(p, podMonitorRBACManager, "crossplane-rbac-manager", "metrics"),
		p.key(podMonitorCrossplane):  podMonitor(p, podMonitorCrossplane, "crossplane", "metrics"),
		p.key(podMonitorProviders):   podMonitor(p, podMonitorProviders, "crossplane-providers", "http-prom"),
		p.key(releasePrometheus):     release(p),
		p.key(usageRBACManager):      usage(p, usageRBACManager, podMonitorRBACManager),
		p.key(usageCrossplane):       usage(p, usageCrossplane, podMonitorCrossplane),
		p.key(usageProviders):        usage(p, usageProviders, podMonitorProviders),
	}
}

func objectPolicies(p *parameters) *[]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem {
	if len(p.managementPolicy) == 0 {
		return nil
	}
	out := make([]kubernetesv1alpha1.ObjectSpecManagementPoliciesItem, len(p.managementPolicy))
	for i, m := range p.managementPolicy {
		out[i] = kubernetesv1alpha1.ObjectSpecManagementPoliciesItem(m)
	}
	return &out
}

func releasePolicies(p *parameters) *[]helmv1beta1.ReleaseSpecManagementPoliciesItem {
	if len(p.managementPolicy) == 0 {
		return nil
	}
	out := make([]helmv1beta1.ReleaseSpecManagementPoliciesItem, len(p.managementPolicy))
	for i, m := range p.managementPolicy {
		out[i] = helmv1beta1.ReleaseSpecManagementPoliciesItem(m)
	}
	return &out
}

// podMonitor is an Object that creates a PodMonitor named app in the
// operators namespace, scraping the pods labelled app=<app>.
func podMonitor(p *parameters, name, app, port string) *kubernetesv1alpha1.Object {
	m := p.metadata(name)
	m.Labels = &map[string]string{"type": name}
	return &kubernetesv1alpha1.Object{
		APIVersion: ptr.To(kubernetesv1alpha1.ObjectAPIVersionkubernetesMCrossplaneIoV1Alpha1),
		Kind:       ptr.To(kubernetesv1alpha1.ObjectKindObject),
		Metadata:   m,
		Spec: &kubernetesv1alpha1.ObjectSpec{
			ManagementPolicies: objectPolicies(p),
			ProviderConfigRef: &kubernetesv1alpha1.ObjectSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.id),
			},
			Watch: ptr.To(false),
			ForProvider: &kubernetesv1alpha1.ObjectSpecForProvider{
				Manifest: &map[string]any{
					"apiVersion": "monitoring.coreos.com/v1",
					"kind":       "PodMonitor",
					"metadata": map[string]any{
						"labels":    map[string]any{"app": app},
						"name":      app,
						"namespace": namespace,
					},
					"spec": map[string]any{
						"namespaceSelector":   map[string]any{"matchNames": []any{"crossplane-system", "upbound-system"}},
						"podMetricsEndpoints": []any{map[string]any{"port": port}},
						"selector":            map[string]any{"matchLabels": map[string]any{"app": app}},
					},
				},
			},
		},
	}
}

// release is the kube-prometheus-stack Helm release. It carries the XR's
// labels and annotations, and adopts the release named oss.
func release(p *parameters) *helmv1beta1.Release {
	m := p.metadata(releasePrometheus)
	if len(p.labels) > 0 {
		m.Labels = &p.labels
	}
	ann := maps.Clone(p.annotations)
	if ann == nil {
		ann = map[string]string{}
	}
	ann[externalNameAnnKey] = releaseExternal
	m.Annotations = &ann
	return &helmv1beta1.Release{
		APIVersion: ptr.To(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
		Kind:       ptr.To(helmv1beta1.ReleaseKindRelease),
		Metadata:   m,
		Spec: &helmv1beta1.ReleaseSpec{
			ManagementPolicies: releasePolicies(p),
			ProviderConfigRef: &helmv1beta1.ReleaseSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.id),
			},
			RollbackLimit: ptr.To(int32(10)),
			ForProvider: &helmv1beta1.ReleaseSpecForProvider{
				Chart: &helmv1beta1.ReleaseSpecForProviderChart{
					Name:       ptr.To("kube-prometheus-stack"),
					Repository: ptr.To("https://prometheus-community.github.io/helm-charts"),
					Version:    ptr.To(p.prometheusVersion),
				},
				Namespace: ptr.To(namespace),
				Wait:      ptr.To(false),
				Values: &helmv1beta1.ReleaseSpecForProviderValues{
					"prometheus": map[string]any{
						"prometheusSpec": map[string]any{
							"podMonitorSelectorNilUsesHelmValues":     false,
							"probeSelectorNilUsesHelmValues":          false,
							"ruleSelectorNilUsesHelmValues":           false,
							"serviceMonitorSelectorNilUsesHelmValues": false,
						},
					},
				},
			},
		},
	}
}

// usage keeps the Prometheus release until the PodMonitor labelled
// type=<monitor> is gone. There is no generated model for a Usage.
func usage(p *parameters, name, monitor string) map[string]any {
	return map[string]any{
		"apiVersion": "protection.crossplane.io/v1beta1",
		"kind":       "Usage",
		"metadata":   map[string]any{"name": string(p.key(name))},
		"spec": map[string]any{
			"by": map[string]any{
				"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
				"kind":       "Object",
				"resourceSelector": map[string]any{
					"matchControllerRef": true,
					"matchLabels":        map[string]any{"type": monitor},
				},
			},
			"of": map[string]any{
				"apiVersion":       "helm.m.crossplane.io/v1beta1",
				"kind":             "Release",
				"resourceSelector": map[string]any{"matchControllerRef": true},
			},
		},
	}
}
