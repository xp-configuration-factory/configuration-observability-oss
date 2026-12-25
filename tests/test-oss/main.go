// Package main generates the composition tests for the Oss composition.
package main

import (
	"fmt"
	"os"

	"sigs.k8s.io/yaml"
)

func main() {
	var tests []any
	// Tests 1-7: the example XR examples/xr-oss.yaml, whose parameters.id is "test-cluster".
	for _, t := range expectationTests(xrOssPath, "test-cluster", []string{
		"Test - 1 - For PodMonitor for Crossplane RBAC Manager",
		"Test - 2 - For PodMonitor for Crossplane Operator is created",
		"Test - 3 - For PodMonitor for Crossplane is created",
		"Test - 4 - For Helm Release for Prometheus is created",
		"Test - 5 - For Usage linking PodMonitor RBAC Manager to Prometheus Release",
		"Test - 6 - For Usage linking PodMonitor Crossplane to Prometheus Release",
		"Test - 7 - For Usage linking PodMonitor Providers to Prometheus Release",
	}) {
		tests = append(tests, t)
	}
	// Tests 8-14: the example XR examples/oss.yaml, whose parameters.id is "configuration-observability-oss".
	for _, t := range expectationTests(ossPath, "configuration-observability-oss", []string{
		"Test - 8 - For PodMonitor for Crossplane RBAC Manager (oss.yaml)",
		"Test - 9 - For PodMonitor for Crossplane Operator (oss.yaml)",
		"Test - 10 - For PodMonitor for Crossplane Providers (oss.yaml)",
		"Test - 11 - For Helm Release for Prometheus (oss.yaml)",
		"Test - 12 - For Usage linking PodMonitor RBAC Manager to Prometheus Release (oss.yaml)",
		"Test - 13 - For Usage linking PodMonitor Crossplane to Prometheus Release (oss.yaml)",
		"Test - 14 - For Usage linking PodMonitor Providers to Prometheus Release (oss.yaml)",
	}) {
		tests = append(tests, t)
	}
	if len(tests) == 0 { // an empty items list is not an error to up: the run would just have fewer tests
		fmt.Fprintln(os.Stderr, "no tests generated")
		os.Exit(1)
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}
