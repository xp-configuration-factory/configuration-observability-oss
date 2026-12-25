package main

import (
	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource/composite"

	observev1alpha1 "dev.upbound.io/models/io/upbound/platform/observe/v1alpha1"
)

const defaultPrometheusVersion = "79.1.1"

// parameters are the XR's spec.parameters and the metadata of the XR that the
// Prometheus release inherits.
type parameters struct {
	id                string
	managementPolicy  []string
	prometheusVersion string
	labels            map[string]string
	annotations       map[string]string
}

// parseParameters reads the XR's spec.parameters. Only that sub-object is
// converted to the generated model: the model types status.conditions in a way
// that rejects the generic list Crossplane passes at runtime.
func parseParameters(xr *composite.Unstructured) (*parameters, error) {
	var in observev1alpha1.OssSpecParameters
	if raw, err := xr.GetValue("spec.parameters"); err == nil {
		if err := convertViaJSON(&in, raw); err != nil {
			return nil, errors.Wrap(err, "cannot convert spec.parameters")
		}
	}
	if in.ID == nil {
		return nil, errors.New("spec.parameters.id is required")
	}
	p := &parameters{
		id:                *in.ID,
		prometheusVersion: defaultPrometheusVersion,
		labels:            xr.GetLabels(),
		annotations:       xr.GetAnnotations(),
	}
	if in.ManagementPolicies != nil {
		for _, m := range *in.ManagementPolicies {
			p.managementPolicy = append(p.managementPolicy, string(m))
		}
	}
	if in.Operators != nil && in.Operators.Prometheus != nil && in.Operators.Prometheus.Version != nil && *in.Operators.Prometheus.Version != "" {
		p.prometheusVersion = *in.Operators.Prometheus.Version
	}
	return p, nil
}
