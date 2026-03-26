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

var resourcesNamespace string

var resourcesCmd = &cobra.Command{
	Use:   "resources",
	Short: "Analyse resource requests vs actual usage",
	Long:  "Compare CPU/memory requests and limits against actual usage to find over- or under-provisioned workloads.",
	RunE:  runResources,
}

func init() {
	resourcesCmd.Flags().StringVarP(&resourcesNamespace, "namespace", "n", "", "namespace to analyse (default: all)")
	rootCmd.AddCommand(resourcesCmd)
}

func runResources(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return err
	}
	mc, err := kube.NewMetricsClient(kubeconfig)
	if err != nil {
		return err
	}

	ctx := context.Background()
	ns := resourcesNamespace

	pods, err := clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing pods: %w", err)
	}

	podMetrics, err := mc.MetricsV1beta1().PodMetricses(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("fetching pod metrics: %w", err)
	}

	// Build metrics lookup: namespace/name -> (cpuMillis, memBytes)
	type usage struct{ cpu, mem int64 }
	metricsMap := make(map[string]usage)
	for _, pm := range podMetrics.Items {
		var u usage
		for _, c := range pm.Containers {
			u.cpu += c.Usage.Cpu().MilliValue()
			u.mem += c.Usage.Memory().Value()
		}
		metricsMap[pm.Namespace+"/"+pm.Name] = u
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAMESPACE\tPOD\tCPU REQ\tCPU USED\tCPU VERDICT\tMEM REQ\tMEM USED\tMEM VERDICT")

	overProvCPU, underProvCPU := 0, 0
	overProvMem, underProvMem := 0, 0
	analysed := 0

	for _, pod := range pods.Items {
		key := pod.Namespace + "/" + pod.Name
		actual, hasMetrics := metricsMap[key]
		if !hasMetrics {
			continue
		}

		// Sum requests across containers
		var cpuReq, memReq int64
		for _, container := range pod.Spec.Containers {
			if req, ok := container.Resources.Requests["cpu"]; ok {
				cpuReq += req.MilliValue()
			}
			if req, ok := container.Resources.Requests["memory"]; ok {
				memReq += req.Value()
			}
		}

		cpuVerdict := assessUsage(cpuReq, actual.cpu)
		memVerdict := assessUsage(memReq, actual.mem/(1024*1024), memReq/(1024*1024))

		switch cpuVerdict {
		case "OVER":
			overProvCPU++
		case "UNDER":
			underProvCPU++
		}
		switch memVerdict {
		case "OVER":
			overProvMem++
		case "UNDER":
			underProvMem++
		}

		cpuVerdictStr := colorVerdict(cpuVerdict)
		memVerdictStr := colorVerdict(memVerdict)

		fmt.Fprintf(w, "%s\t%s\t%dm\t%dm\t%s\t%dMi\t%dMi\t%s\n",
			pod.Namespace, truncate(pod.Name, 35),
			cpuReq, actual.cpu, cpuVerdictStr,
			memReq/(1024*1024), actual.mem/(1024*1024), memVerdictStr)
		analysed++
	}
	w.Flush()

	if analysed == 0 {
		fmt.Println("No pods with metrics found.")
		return nil
	}

	// Summary
	fmt.Println()
	output.Bold.Printf("Resource Analysis (%d pods):\n", analysed)
	if overProvCPU > 0 {
		output.Warn(os.Stdout, "%d pods over-provisioned on CPU (using <25%% of requests)", overProvCPU)
	}
	if underProvCPU > 0 {
		output.Error(os.Stdout, "%d pods under-provisioned on CPU (using >90%% of requests)", underProvCPU)
	}
	if overProvMem > 0 {
		output.Warn(os.Stdout, "%d pods over-provisioned on memory (using <25%% of requests)", overProvMem)
	}
	if underProvMem > 0 {
		output.Error(os.Stdout, "%d pods under-provisioned on memory (using >90%% of requests)", underProvMem)
	}
	if overProvCPU == 0 && underProvCPU == 0 && overProvMem == 0 && underProvMem == 0 {
		output.OK(os.Stdout, "All pods are reasonably provisioned")
	}

	return nil
}

// assessUsage compares requested vs actual. If extraArgs are provided, they override
// the values used for comparison (used for memory unit conversion).
func assessUsage(requested, actual int64, overrides ...int64) string {
	req, act := requested, actual
	if len(overrides) >= 2 {
		act = overrides[0]
		req = overrides[1]
	}
	if req == 0 {
		return "NO REQ"
	}
	ratio := float64(act) / float64(req)
	switch {
	case ratio < 0.25:
		return "OVER"
	case ratio > 0.90:
		return "UNDER"
	default:
		return "OK"
	}
}

func colorVerdict(v string) string {
	switch v {
	case "OK":
		return output.Green.Sprint(v)
	case "OVER":
		return output.Yellow.Sprint(v)
	case "UNDER":
		return output.Red.Sprint(v)
	case "NO REQ":
		return output.Cyan.Sprint(v)
	default:
		return v
	}
}

func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max-3] + "..."
	}
	return s
}
