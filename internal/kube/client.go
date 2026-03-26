package kube

import (
	"fmt"
	"path/filepath"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

// NewClient creates a Kubernetes clientset. It tries in-cluster config first,
// then falls back to the provided kubeconfig path or the default ~/.kube/config.
func NewClient(kubeconfigPath string) (*kubernetes.Clientset, error) {
	config, err := BuildRestConfig(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("building kubeconfig: %w", err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("creating kubernetes client: %w", err)
	}
	return clientset, nil
}

// BuildRestConfig returns a rest.Config for the cluster.
func BuildRestConfig(kubeconfigPath string) (*rest.Config, error) {
	return buildConfig(kubeconfigPath)
}

func buildConfig(kubeconfigPath string) (*rest.Config, error) {
	// Try in-cluster config first (for running inside a pod)
	if config, err := rest.InClusterConfig(); err == nil {
		return config, nil
	}

	// Resolve kubeconfig path
	if kubeconfigPath == "" {
		if home := homedir.HomeDir(); home != "" {
			kubeconfigPath = filepath.Join(home, ".kube", "config")
		} else {
			return nil, fmt.Errorf("kubeconfig not specified and home directory not found")
		}
	}

	return clientcmd.BuildConfigFromFlags("", kubeconfigPath)
}
