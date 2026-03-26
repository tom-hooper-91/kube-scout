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

var deploymentsNamespace string

var deploymentsCmd = &cobra.Command{
	Use:     "deployments",
	Aliases: []string{"deploy"},
	Short:   "List deployments in the cluster",
	Long:    "Display deployments with their ready/desired replica counts.",
	RunE:    runDeployments,
}

func init() {
	deploymentsCmd.Flags().StringVarP(&deploymentsNamespace, "namespace", "n", "", "namespace to list deployments from (default: all namespaces)")
	rootCmd.AddCommand(deploymentsCmd)
}

func runDeployments(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()

	ns := deploymentsNamespace
	showNamespace := ns == ""

	deployments, err := clientset.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing deployments: %w", err)
	}

	if len(deployments.Items) == 0 {
		fmt.Println("No deployments found.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)

	if showNamespace {
		fmt.Fprintln(w, "NAMESPACE\tNAME\tREADY\tUP-TO-DATE\tAVAILABLE\tAGE")
	} else {
		fmt.Fprintln(w, "NAME\tREADY\tUP-TO-DATE\tAVAILABLE\tAGE")
	}

	for _, deploy := range deployments.Items {
		desired := int32(0)
		if deploy.Spec.Replicas != nil {
			desired = *deploy.Spec.Replicas
		}

		age := time.Since(deploy.CreationTimestamp.Time).Round(time.Second)

		if showNamespace {
			fmt.Fprintf(w, "%s\t%s\t%d/%d\t%d\t%d\t%s\n",
				deploy.Namespace, deploy.Name,
				deploy.Status.ReadyReplicas, desired,
				deploy.Status.UpdatedReplicas,
				deploy.Status.AvailableReplicas,
				formatAge(age))
		} else {
			fmt.Fprintf(w, "%s\t%d/%d\t%d\t%d\t%s\n",
				deploy.Name,
				deploy.Status.ReadyReplicas, desired,
				deploy.Status.UpdatedReplicas,
				deploy.Status.AvailableReplicas,
				formatAge(age))
		}
	}

	return w.Flush()
}
