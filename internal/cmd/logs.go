package cmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	corev1 "k8s.io/api/core/v1"
)

var (
	logsNamespace string
	logsFollow    bool
	logsTail      int64
	logsContainer string
	logsPrevious  bool
)

var logsCmd = &cobra.Command{
	Use:   "logs <pod-name>",
	Short: "Stream pod logs",
	Long:  "View or stream logs from a pod's containers.",
	Args:  cobra.ExactArgs(1),
	RunE:  runLogs,
}

func init() {
	logsCmd.Flags().StringVarP(&logsNamespace, "namespace", "n", "default", "namespace of the pod")
	logsCmd.Flags().BoolVarP(&logsFollow, "follow", "f", false, "stream logs in real-time")
	logsCmd.Flags().Int64Var(&logsTail, "tail", 50, "number of lines to show from the end")
	logsCmd.Flags().StringVarP(&logsContainer, "container", "c", "", "container name (for multi-container pods)")
	logsCmd.Flags().BoolVarP(&logsPrevious, "previous", "p", false, "show logs from the previous container instance")
	rootCmd.AddCommand(logsCmd)
}

func runLogs(cmd *cobra.Command, args []string) error {
	podName := args[0]

	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()

	logOpts := &corev1.PodLogOptions{
		Follow:    logsFollow,
		TailLines: &logsTail,
		Previous:  logsPrevious,
	}

	if logsContainer != "" {
		logOpts.Container = logsContainer
	}

	stream, err := clientset.CoreV1().Pods(logsNamespace).GetLogs(podName, logOpts).Stream(ctx)
	if err != nil {
		return fmt.Errorf("getting logs for %s/%s: %w", logsNamespace, podName, err)
	}
	defer stream.Close()

	if _, err := io.Copy(os.Stdout, stream); err != nil {
		return fmt.Errorf("streaming logs: %w", err)
	}

	return nil
}
