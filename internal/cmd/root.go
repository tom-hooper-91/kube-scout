package cmd

import (
	"github.com/spf13/cobra"
)

var kubeconfig string

var rootCmd = &cobra.Command{
	Use:   "kube-scout",
	Short: "A Kubernetes cluster explorer and health monitor",
	Long:  "kube-scout connects to your Kubernetes cluster and provides useful insights about what's running, what's healthy, and what's broken.",
}

func init() {
	rootCmd.PersistentFlags().StringVar(&kubeconfig, "kubeconfig", "", "path to kubeconfig file (defaults to ~/.kube/config)")
}

func Execute() error {
	return rootCmd.Execute()
}
