package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var clusterCmd = &cobra.Command{
	Use:   "cluster",
	Short: "Show cluster information",
	Long:  "Display cluster version, node count, and node status.",
	RunE:  runCluster,
}

func init() {
	rootCmd.AddCommand(clusterCmd)
}

func runCluster(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()

	// Get server version
	serverVersion, err := clientset.Discovery().ServerVersion()
	if err != nil {
		return fmt.Errorf("getting server version: %w", err)
	}

	fmt.Printf("Cluster Version: %s\n", serverVersion.GitVersion)
	fmt.Printf("Platform:        %s\n", serverVersion.Platform)
	fmt.Println()

	// Get nodes
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing nodes: %w", err)
	}

	fmt.Printf("Nodes: %d\n\n", len(nodes.Items))

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tSTATUS\tROLES\tAGE\tVERSION")

	for _, node := range nodes.Items {
		status := "NotReady"
		for _, condition := range node.Status.Conditions {
			if condition.Type == "Ready" && condition.Status == "True" {
				status = "Ready"
				break
			}
		}

		roles := ""
		for label := range node.Labels {
			if label == "node-role.kubernetes.io/control-plane" {
				roles = "control-plane"
			}
		}
		if roles == "" {
			roles = "<none>"
		}

		age := time.Since(node.CreationTimestamp.Time).Round(time.Second)
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			node.Name, status, roles, formatAge(age), node.Status.NodeInfo.KubeletVersion)
	}

	return w.Flush()
}

func formatAge(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
