package main

import (
	"context"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

func xrJSON(meta, params string) string {
	return `{"apiVersion":"observe.platform.upbound.io/v1alpha1","kind":"Oss","metadata":{"name":"o","namespace":"default"` + meta + `},"spec":{"parameters":` + params + `}}`
}

func run(t *testing.T, xr string) *fnv1.RunFunctionResponse {
	t.Helper()
	req := &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{Composite: &fnv1.Resource{Resource: resource.MustStructJSON(xr)}},
	}
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

func desired(t *testing.T, rsp *fnv1.RunFunctionResponse, name string) map[string]any {
	t.Helper()
	r, ok := rsp.GetDesired().GetResources()[name]
	if !ok {
		t.Fatalf("%s: not composed", name)
	}
	return r.GetResource().AsMap()
}

func wantPodMonitor(id, pc, typ, app, port string, policies []any) map[string]any {
	return map[string]any{
		"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
		"kind":       "Object",
		"metadata": map[string]any{
			"name":   typ + "-" + id,
			"labels": map[string]any{"type": typ},
		},
		"spec": map[string]any{
			"managementPolicies": policies,
			"providerConfigRef":  map[string]any{"kind": "ProviderConfig", "name": pc},
			"watch":              false,
			"forProvider": map[string]any{"manifest": map[string]any{
				"apiVersion": "monitoring.coreos.com/v1",
				"kind":       "PodMonitor",
				"metadata":   map[string]any{"labels": map[string]any{"app": app}, "name": app, "namespace": "operators"},
				"spec": map[string]any{
					"namespaceSelector":   map[string]any{"matchNames": []any{"crossplane-system", "upbound-system"}},
					"podMetricsEndpoints": []any{map[string]any{"port": port}},
					"selector":            map[string]any{"matchLabels": map[string]any{"app": app}},
				},
			}},
		},
	}
}

func wantUsage(id, name, monitor string) map[string]any {
	return map[string]any{
		"apiVersion": "protection.crossplane.io/v1beta1",
		"kind":       "Usage",
		"metadata":   map[string]any{"name": name + "-" + id},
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

func wantRelease(id, pc, version string, policies []any, labels, annotations map[string]any) map[string]any {
	meta := map[string]any{"name": "releaseprometheus-" + id, "annotations": annotations}
	if labels != nil {
		meta["labels"] = labels
	}
	return map[string]any{
		"apiVersion": "helm.m.crossplane.io/v1beta1",
		"kind":       "Release",
		"metadata":   meta,
		"spec": map[string]any{
			"managementPolicies": policies,
			"providerConfigRef":  map[string]any{"kind": "ProviderConfig", "name": pc},
			"rollbackLimit":      float64(10),
			"forProvider": map[string]any{
				"chart": map[string]any{
					"name":       "kube-prometheus-stack",
					"repository": "https://prometheus-community.github.io/helm-charts",
					"version":    version,
				},
				"namespace": "operators",
				"wait":      false,
				"values": map[string]any{"prometheus": map[string]any{"prometheusSpec": map[string]any{
					"podMonitorSelectorNilUsesHelmValues":     false,
					"probeSelectorNilUsesHelmValues":          false,
					"ruleSelectorNilUsesHelmValues":           false,
					"serviceMonitorSelectorNilUsesHelmValues": false,
				}}},
			},
		},
	}
}

func TestRunFunction(t *testing.T) {
	all := []any{"*"}
	cases := map[string]struct {
		meta, params string
		id, pc       string
		policies     []any
		version      string
		labels       map[string]any
		annotations  map[string]any
	}{
		"Defaults": {
			params:      `{"id":"test-cluster","managementPolicies":["*"]}`,
			id:          "test-cluster",
			pc:          "test-cluster",
			policies:    all,
			version:     "79.1.1",
			annotations: map[string]any{"crossplane.io/external-name": "oss"},
		},
		"IDIsLowercased": {
			params:      `{"id":"Test-Cluster","managementPolicies":["*"]}`,
			id:          "test-cluster",
			pc:          "Test-Cluster",
			policies:    all,
			version:     "79.1.1",
			annotations: map[string]any{"crossplane.io/external-name": "oss"},
		},
		"VersionAndPolicies": {
			params:      `{"id":"c","managementPolicies":["Create","Observe","Update"],"operators":{"prometheus":{"version":"80.0.0"}}}`,
			id:          "c",
			pc:          "c",
			policies:    []any{"Create", "Observe", "Update"},
			version:     "80.0.0",
			annotations: map[string]any{"crossplane.io/external-name": "oss"},
		},
		"EmptyVersionIsDefault": {
			params:      `{"id":"c","managementPolicies":["*"],"operators":{"prometheus":{"version":""}}}`,
			id:          "c",
			pc:          "c",
			policies:    all,
			version:     "79.1.1",
			annotations: map[string]any{"crossplane.io/external-name": "oss"},
		},
		"ReleaseInheritsXRMetadata": {
			meta:        `,"labels":{"team":"a"},"annotations":{"note":"x","crossplane.io/external-name":"other"}`,
			params:      `{"id":"c","managementPolicies":["*"]}`,
			id:          "c",
			pc:          "c",
			policies:    all,
			version:     "79.1.1",
			labels:      map[string]any{"team": "a"},
			annotations: map[string]any{"note": "x", "crossplane.io/external-name": "oss"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(tc.meta, tc.params))
			if f := fatals(rsp); len(f) != 0 {
				t.Fatalf("fatal results: %q", f)
			}
			want := map[string]map[string]any{
				"podmonitorcrossplanerbacmanager-" + tc.id:                  wantPodMonitor(tc.id, tc.pc, "podmonitorcrossplanerbacmanager", "crossplane-rbac-manager", "metrics", tc.policies),
				"podmonitorcrossplane-" + tc.id:                             wantPodMonitor(tc.id, tc.pc, "podmonitorcrossplane", "crossplane", "metrics", tc.policies),
				"podmonitorcrossplaneproviders-" + tc.id:                    wantPodMonitor(tc.id, tc.pc, "podmonitorcrossplaneproviders", "crossplane-providers", "http-prom", tc.policies),
				"releaseprometheus-" + tc.id:                                wantRelease(tc.id, tc.pc, tc.version, tc.policies, tc.labels, tc.annotations),
				"usageprometheusbypodmonitorcrossplanerbacmanager-" + tc.id: wantUsage(tc.id, "usageprometheusbypodmonitorcrossplanerbacmanager", "podMonitorCrossplaneRbacManager"),
				"usageprometheusbypodmonitorcrossplane-" + tc.id:            wantUsage(tc.id, "usageprometheusbypodmonitorcrossplane", "podMonitorCrossplane"),
				"usageprometheusbypodmonitorproviders-" + tc.id:             wantUsage(tc.id, "usageprometheusbypodmonitorproviders", "podMonitorCrossplaneProviders"),
			}
			// The type label carries the camelCase name.
			for _, k := range []struct{ key, typ string }{
				{"podmonitorcrossplanerbacmanager-", "podMonitorCrossplaneRbacManager"},
				{"podmonitorcrossplane-", "podMonitorCrossplane"},
				{"podmonitorcrossplaneproviders-", "podMonitorCrossplaneProviders"},
			} {
				want[k.key+tc.id]["metadata"].(map[string]any)["labels"] = map[string]any{"type": k.typ}
			}

			var got []string
			for n := range rsp.GetDesired().GetResources() {
				got = append(got, n)
			}
			var wantNames []string
			for n := range want {
				wantNames = append(wantNames, n)
			}
			slices.Sort(got)
			slices.Sort(wantNames)
			if diff := cmp.Diff(wantNames, got); diff != "" {
				t.Fatalf("desired resource names (-want +got):\n%s", diff)
			}
			for n, w := range want {
				if diff := cmp.Diff(w, desired(t, rsp, n)); diff != "" {
					t.Errorf("%s (-want +got):\n%s", n, diff)
				}
			}
		})
	}
}

func TestRunFunctionMissingID(t *testing.T) {
	rsp := run(t, xrJSON("", `{"managementPolicies":["*"]}`))
	if got := fatals(rsp); len(got) != 1 || got[0] != "spec.parameters.id is required" {
		t.Errorf("fatal results: got %q", got)
	}
	if n := len(rsp.GetDesired().GetResources()); n != 0 {
		t.Errorf("desired resources: want none, got %d", n)
	}
}
