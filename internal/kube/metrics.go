package kube

import (
	"fmt"

	metricsv "k8s.io/metrics/pkg/client/clientset/versioned"
)

// NewMetricsClient creates a Kubernetes metrics clientset.
func NewMetricsClient(kubeconfigPath string) (*metricsv.Clientset, error) {
	config, err := buildConfig(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("building kubeconfig: %w", err)
	}
	mc, err := metricsv.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("creating metrics client: %w", err)
	}
	return mc, nil
}
