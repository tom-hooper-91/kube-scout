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

var podsNamespace string
var podsAllNamespaces bool

var podsCmd = &cobra.Command{
	Use:   "pods",
	Short: "List pods in the cluster",
	Long:  "Display pods with their status, restarts, and age.",
	RunE:  runPods,
}

func init() {
	podsCmd.Flags().StringVarP(&podsNamespace, "namespace", "n", "", "namespace to list pods from (default: all namespaces)")
	podsCmd.Flags().BoolVarP(&podsAllNamespaces, "all-namespaces", "A", false, "list pods across all namespaces")
	rootCmd.AddCommand(podsCmd)
}

func runPods(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()

	ns := podsNamespace
	showNamespace := false
	if podsAllNamespaces || ns == "" {
		ns = ""
		showNamespace = true
	}

	pods, err := clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing pods: %w", err)
	}

	if len(pods.Items) == 0 {
		fmt.Println("No pods found.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)

	if showNamespace {
		fmt.Fprintln(w, "NAMESPACE\tNAME\tREADY\tSTATUS\tRESTARTS\tAGE")
	} else {
		fmt.Fprintln(w, "NAME\tREADY\tSTATUS\tRESTARTS\tAGE")
	}

	for _, pod := range pods.Items {
		ready := 0
		total := len(pod.Spec.Containers)
		var restarts int32

		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Ready {
				ready++
			}
			restarts += cs.RestartCount
		}

		status := string(pod.Status.Phase)
		// Use more specific status from container statuses
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
				status = cs.State.Waiting.Reason
				break
			}
			if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" {
				status = cs.State.Terminated.Reason
				break
			}
		}

		age := time.Since(pod.CreationTimestamp.Time).Round(time.Second)

		if showNamespace {
			fmt.Fprintf(w, "%s\t%s\t%d/%d\t%s\t%d\t%s\n",
				pod.Namespace, pod.Name, ready, total, status, restarts, formatAge(age))
		} else {
			fmt.Fprintf(w, "%s\t%d/%d\t%s\t%d\t%s\n",
				pod.Name, ready, total, status, restarts, formatAge(age))
		}
	}

	return w.Flush()
}
