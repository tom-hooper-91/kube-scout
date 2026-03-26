package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	"github.com/tomh/kube-scout/internal/output"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var topNamespace string

var topCmd = &cobra.Command{
	Use:   "top [nodes|pods]",
	Short: "Show CPU and memory usage",
	Long:  "Display actual CPU and memory usage for nodes or pods (requires metrics-server).",
	Args:  cobra.ExactArgs(1),
	RunE:  runTop,
}

func init() {
	topCmd.Flags().StringVarP(&topNamespace, "namespace", "n", "", "namespace for pod metrics (default: all)")
	rootCmd.AddCommand(topCmd)
}

func runTop(cmd *cobra.Command, args []string) error {
	switch args[0] {
	case "nodes", "node":
		return runTopNodes()
	case "pods", "pod":
		return runTopPods()
	default:
		return fmt.Errorf("unknown resource %q — use 'nodes' or 'pods'", args[0])
	}
}

func runTopNodes() error {
	mc, err := kube.NewMetricsClient(kubeconfig)
	if err != nil {
		return err
	}
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return err
	}

	ctx := context.Background()

	nodeMetrics, err := mc.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("fetching node metrics (is metrics-server installed?): %w", err)
	}

	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing nodes: %w", err)
	}

	// Build capacity map
	capacityMap := make(map[string]struct{ cpuMillis, memBytes int64 })
	for _, node := range nodes.Items {
		cpu := node.Status.Allocatable.Cpu().MilliValue()
		mem := node.Status.Allocatable.Memory().Value()
		capacityMap[node.Name] = struct{ cpuMillis, memBytes int64 }{cpu, mem}
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tCPU (used)\tCPU (%)\tMEMORY (used)\tMEMORY (%)")

	for _, nm := range nodeMetrics.Items {
		cpuUsed := nm.Usage.Cpu().MilliValue()
		memUsed := nm.Usage.Memory().Value()

		cpuPct, memPct := 0.0, 0.0
		if cap, ok := capacityMap[nm.Name]; ok {
			if cap.cpuMillis > 0 {
				cpuPct = float64(cpuUsed) / float64(cap.cpuMillis) * 100
			}
			if cap.memBytes > 0 {
				memPct = float64(memUsed) / float64(cap.memBytes) * 100
			}
		}

		cpuColor := output.Green
		if cpuPct > 80 {
			cpuColor = output.Red
		} else if cpuPct > 50 {
			cpuColor = output.Yellow
		}
		memColor := output.Green
		if memPct > 80 {
			memColor = output.Red
		} else if memPct > 50 {
			memColor = output.Yellow
		}

		fmt.Fprintf(w, "%s\t%dm\t%s\t%dMi\t%s\n",
			nm.Name,
			cpuUsed, cpuColor.Sprintf("%.1f%%", cpuPct),
			memUsed/(1024*1024), memColor.Sprintf("%.1f%%", memPct))
	}

	return w.Flush()
}

func runTopPods() error {
	mc, err := kube.NewMetricsClient(kubeconfig)
	if err != nil {
		return err
	}

	ctx := context.Background()
	ns := topNamespace

	podMetrics, err := mc.MetricsV1beta1().PodMetricses(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("fetching pod metrics (is metrics-server installed?): %w", err)
	}

	if len(podMetrics.Items) == 0 {
		fmt.Println("No pod metrics available.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	showNs := ns == ""

	if showNs {
		fmt.Fprintln(w, "NAMESPACE\tNAME\tCPU (used)\tMEMORY (used)")
	} else {
		fmt.Fprintln(w, "NAME\tCPU (used)\tMEMORY (used)")
	}

	for _, pm := range podMetrics.Items {
		var totalCPU, totalMem int64
		for _, c := range pm.Containers {
			totalCPU += c.Usage.Cpu().MilliValue()
			totalMem += c.Usage.Memory().Value()
		}

		if showNs {
			fmt.Fprintf(w, "%s\t%s\t%dm\t%dMi\n",
				pm.Namespace, pm.Name, totalCPU, totalMem/(1024*1024))
		} else {
			fmt.Fprintf(w, "%s\t%dm\t%dMi\n",
				pm.Name, totalCPU, totalMem/(1024*1024))
		}
	}

	return w.Flush()
}
