package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	"github.com/tomh/kube-scout/internal/output"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var diagnoseNamespace string

var diagnoseCmd = &cobra.Command{
	Use:   "diagnose <pod-name>",
	Short: "Diagnose why a pod is unhealthy",
	Long:  "Show detailed diagnostic information for a pod: events, container statuses, resource requests/limits, and recent logs.",
	Args:  cobra.ExactArgs(1),
	RunE:  runDiagnose,
}

func init() {
	diagnoseCmd.Flags().StringVarP(&diagnoseNamespace, "namespace", "n", "default", "namespace of the pod")
	rootCmd.AddCommand(diagnoseCmd)
}

func runDiagnose(cmd *cobra.Command, args []string) error {
	podName := args[0]

	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()

	pod, err := clientset.CoreV1().Pods(diagnoseNamespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("getting pod %s/%s: %w", diagnoseNamespace, podName, err)
	}

	// --- Pod Overview ---
	output.Section("Pod: %s/%s", pod.Namespace, pod.Name)
	fmt.Printf("  Phase:    %s\n", output.ColoredStatus(string(pod.Status.Phase)))
	fmt.Printf("  Node:     %s\n", valueOrDefault(pod.Spec.NodeName, "<unscheduled>"))
	fmt.Printf("  IP:       %s\n", valueOrDefault(pod.Status.PodIP, "<none>"))

	// --- Container Statuses ---
	output.Section("Containers")
	for _, cs := range pod.Status.ContainerStatuses {
		stateStr, reason := containerStateInfo(cs)
		fmt.Printf("  %s:\n", cs.Name)
		fmt.Printf("    State:    %s\n", output.ColoredStatus(stateStr))
		if reason != "" {
			fmt.Printf("    Reason:   %s\n", reason)
		}
		fmt.Printf("    Ready:    %v\n", cs.Ready)
		fmt.Printf("    Restarts: %d\n", cs.RestartCount)

		if cs.LastTerminationState.Terminated != nil {
			t := cs.LastTerminationState.Terminated
			output.Warn(os.Stdout, "Last termination: %s (exit code %d) at %s",
				t.Reason, t.ExitCode, t.FinishedAt.Format("15:04:05"))
		}
	}

	// --- Resource Requests/Limits ---
	output.Section("Resources")
	for _, container := range pod.Spec.Containers {
		fmt.Printf("  %s:\n", container.Name)
		req := container.Resources.Requests
		lim := container.Resources.Limits
		fmt.Printf("    CPU:    requests=%s  limits=%s\n",
			valueOrDefault(req.Cpu().String(), "<none>"),
			valueOrDefault(lim.Cpu().String(), "<none>"))
		fmt.Printf("    Memory: requests=%s  limits=%s\n",
			valueOrDefault(req.Memory().String(), "<none>"),
			valueOrDefault(lim.Memory().String(), "<none>"))
	}

	// --- Events ---
	output.Section("Recent Events")
	events, err := clientset.CoreV1().Events(diagnoseNamespace).List(ctx, metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.name=%s,involvedObject.kind=Pod", podName),
	})
	if err != nil {
		output.Warn(os.Stdout, "Failed to get events: %v", err)
	} else if len(events.Items) == 0 {
		output.Info(os.Stdout, "No events found")
	} else {
		for _, event := range events.Items {
			prefix := output.Green.Sprint("Normal")
			if event.Type == "Warning" {
				prefix = output.Yellow.Sprint("Warning")
			}
			fmt.Printf("  [%s] %s: %s\n", prefix, event.Reason, event.Message)
		}
	}

	// --- Recent Logs ---
	output.Section("Recent Logs (last 10 lines)")
	for _, container := range pod.Spec.Containers {
		tailLines := int64(10)
		logOpts := &corev1.PodLogOptions{
			Container: container.Name,
			TailLines: &tailLines,
			Previous:  false,
		}

		logs, err := clientset.CoreV1().Pods(diagnoseNamespace).GetLogs(podName, logOpts).Stream(ctx)
		if err != nil {
			// Try previous container logs if current fails
			logOpts.Previous = true
			logs, err = clientset.CoreV1().Pods(diagnoseNamespace).GetLogs(podName, logOpts).Stream(ctx)
			if err != nil {
				output.Warn(os.Stdout, "%s: no logs available (%v)", container.Name, err)
				continue
			}
			fmt.Printf("  %s (previous container):\n", container.Name)
		} else {
			fmt.Printf("  %s:\n", container.Name)
		}

		logBytes, _ := io.ReadAll(logs)
		logs.Close()

		lines := strings.Split(strings.TrimSpace(string(logBytes)), "\n")
		for _, line := range lines {
			fmt.Printf("    %s\n", line)
		}
	}

	return nil
}

func containerStateInfo(cs corev1.ContainerStatus) (state, reason string) {
	if cs.State.Running != nil {
		return "Running", ""
	}
	if cs.State.Waiting != nil {
		return cs.State.Waiting.Reason, cs.State.Waiting.Message
	}
	if cs.State.Terminated != nil {
		return cs.State.Terminated.Reason, cs.State.Terminated.Message
	}
	return "Unknown", ""
}

func valueOrDefault(val, def string) string {
	if val == "" || val == "0" {
		return def
	}
	return val
}
