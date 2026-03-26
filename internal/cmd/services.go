package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var servicesNamespace string

var servicesCmd = &cobra.Command{
	Use:     "services",
	Aliases: []string{"svc"},
	Short:   "List services in the cluster",
	Long:    "Display services with their type, cluster IP, and ports.",
	RunE:    runServices,
}

func init() {
	servicesCmd.Flags().StringVarP(&servicesNamespace, "namespace", "n", "", "namespace to list services from (default: all namespaces)")
	rootCmd.AddCommand(servicesCmd)
}

func runServices(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()

	ns := servicesNamespace
	showNamespace := ns == ""

	services, err := clientset.CoreV1().Services(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing services: %w", err)
	}

	if len(services.Items) == 0 {
		fmt.Println("No services found.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)

	if showNamespace {
		fmt.Fprintln(w, "NAMESPACE\tNAME\tTYPE\tCLUSTER-IP\tPORTS\tAGE")
	} else {
		fmt.Fprintln(w, "NAME\tTYPE\tCLUSTER-IP\tPORTS\tAGE")
	}

	for _, svc := range services.Items {
		var ports []string
		for _, p := range svc.Spec.Ports {
			if p.NodePort != 0 {
				ports = append(ports, fmt.Sprintf("%d:%d/%s", p.Port, p.NodePort, p.Protocol))
			} else {
				ports = append(ports, fmt.Sprintf("%d/%s", p.Port, p.Protocol))
			}
		}
		portStr := strings.Join(ports, ",")
		if portStr == "" {
			portStr = "<none>"
		}

		age := time.Since(svc.CreationTimestamp.Time).Round(time.Second)

		if showNamespace {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
				svc.Namespace, svc.Name, svc.Spec.Type, svc.Spec.ClusterIP, portStr, formatAge(age))
		} else {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
				svc.Name, svc.Spec.Type, svc.Spec.ClusterIP, portStr, formatAge(age))
		}
	}

	return w.Flush()
}
