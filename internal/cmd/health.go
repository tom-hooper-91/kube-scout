package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	"github.com/tomh/kube-scout/internal/output"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var healthNamespace string

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Scan cluster for common issues",
	Long:  "Check for crashlooping pods, pending pods, failed jobs, and unready nodes.",
	RunE:  runHealth,
}

func init() {
	healthCmd.Flags().StringVarP(&healthNamespace, "namespace", "n", "", "namespace to scan (default: all namespaces)")
	rootCmd.AddCommand(healthCmd)
}

func runHealth(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()
	healthy, warning, critical := 0, 0, 0

	// --- Nodes ---
	output.Section("Nodes")
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing nodes: %w", err)
	}

	for _, node := range nodes.Items {
		ready := false
		for _, c := range node.Status.Conditions {
			if c.Type == "Ready" && c.Status == "True" {
				ready = true
				break
			}
		}
		if ready {
			output.OK(os.Stdout, "%s is Ready", node.Name)
			healthy++
		} else {
			output.Error(os.Stdout, "%s is NotReady", node.Name)
			critical++
		}
	}

	// --- Pods ---
	output.Section("Pods")
	pods, err := clientset.CoreV1().Pods(healthNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing pods: %w", err)
	}

	crashlooping := 0
	pending := 0
	errored := 0
	podHealthy := 0

	for _, pod := range pods.Items {
		status := string(pod.Status.Phase)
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

		switch status {
		case "CrashLoopBackOff":
			crashlooping++
			output.Error(os.Stdout, "%s/%s — CrashLoopBackOff (restarts: %d)",
				pod.Namespace, pod.Name, totalRestarts(pod))
			critical++
		case "Pending":
			pending++
			reason := getPendingReason(pod)
			output.Warn(os.Stdout, "%s/%s — Pending (%s)", pod.Namespace, pod.Name, reason)
			warning++
		case "Error", "Failed", "ImagePullBackOff", "ErrImagePull", "OOMKilled":
			errored++
			output.Error(os.Stdout, "%s/%s — %s", pod.Namespace, pod.Name, status)
			critical++
		case "Running", "Succeeded", "Completed":
			podHealthy++
			healthy++
		default:
			podHealthy++
			healthy++
		}
	}

	if crashlooping == 0 && pending == 0 && errored == 0 {
		output.OK(os.Stdout, "All %d pods are healthy", len(pods.Items))
	}

	// --- Deployments ---
	output.Section("Deployments")
	deployments, err := clientset.AppsV1().Deployments(healthNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing deployments: %w", err)
	}

	for _, deploy := range deployments.Items {
		desired := int32(0)
		if deploy.Spec.Replicas != nil {
			desired = *deploy.Spec.Replicas
		}
		if deploy.Status.ReadyReplicas == desired {
			output.OK(os.Stdout, "%s/%s — %d/%d ready",
				deploy.Namespace, deploy.Name, deploy.Status.ReadyReplicas, desired)
			healthy++
		} else if deploy.Status.ReadyReplicas > 0 {
			output.Warn(os.Stdout, "%s/%s — %d/%d ready (degraded)",
				deploy.Namespace, deploy.Name, deploy.Status.ReadyReplicas, desired)
			warning++
		} else {
			output.Error(os.Stdout, "%s/%s — 0/%d ready",
				deploy.Namespace, deploy.Name, desired)
			critical++
		}
	}

	// --- Jobs ---
	output.Section("Jobs")
	jobs, err := clientset.BatchV1().Jobs(healthNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing jobs: %w", err)
	}

	failedJobs := 0
	for _, job := range jobs.Items {
		if job.Status.Failed > 0 && job.Status.Succeeded == 0 {
			output.Error(os.Stdout, "%s/%s — %d failed attempt(s)",
				job.Namespace, job.Name, job.Status.Failed)
			critical++
			failedJobs++
		} else if job.Status.Succeeded > 0 {
			output.OK(os.Stdout, "%s/%s — completed", job.Namespace, job.Name)
			healthy++
		} else {
			output.Info(os.Stdout, "%s/%s — running", job.Namespace, job.Name)
			healthy++
		}
	}

	if failedJobs == 0 && len(jobs.Items) > 0 {
		output.OK(os.Stdout, "All %d jobs are healthy", len(jobs.Items))
	}

	// --- Summary ---
	total := healthy + warning + critical
	output.Summary(total, healthy, warning, critical)

	return nil
}

func totalRestarts(pod corev1.Pod) int32 {
	var restarts int32
	for _, cs := range pod.Status.ContainerStatuses {
		restarts += cs.RestartCount
	}
	return restarts
}

func getPendingReason(pod corev1.Pod) string {
	for _, condition := range pod.Status.Conditions {
		if condition.Status == "False" && condition.Message != "" {
			return condition.Message
		}
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Message != "" {
			return cs.State.Waiting.Message
		}
	}
	return "scheduling"
}
