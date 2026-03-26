package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"text/tabwriter"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	"github.com/tomh/kube-scout/internal/output"
	"github.com/tomh/kube-scout/internal/tui"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var (
	dashboardNamespace string
	dashboardNoTUI     bool
	dashboardInterval  int
)

var dashboardCmd = &cobra.Command{
	Use:   "dashboard",
	Short: "Launch the live TUI dashboard",
	Long:  "Full-screen terminal dashboard showing pods, events, and health status with live updates.\nUse --no-tui for a simpler auto-refreshing text mode if the TUI doesn't render correctly.",
	RunE:  runDashboard,
}

func init() {
	dashboardCmd.Flags().StringVarP(&dashboardNamespace, "namespace", "n", "", "namespace to monitor (default: all namespaces)")
	dashboardCmd.Flags().BoolVar(&dashboardNoTUI, "no-tui", false, "use simple auto-refreshing text mode instead of full TUI")
	dashboardCmd.Flags().IntVar(&dashboardInterval, "interval", 5, "refresh interval in seconds (used with --no-tui)")
	rootCmd.AddCommand(dashboardCmd)
}

func runDashboard(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	// Pre-flight check: verify we can list pods before launching TUI
	ctx := context.Background()
	podList, err := clientset.CoreV1().Pods(dashboardNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("pre-flight check failed — cannot list pods: %w", err)
	}
	fmt.Printf("Connected to cluster — found %d pods. ", len(podList.Items))

	if dashboardNoTUI {
		fmt.Println("Starting text-mode dashboard (Ctrl+C to quit)...")
		return runTextDashboard(ctx)
	}

	fmt.Println("Launching TUI... (use --no-tui if display issues occur)")
	time.Sleep(500 * time.Millisecond)

	model := tui.NewModel(clientset, dashboardNamespace)
	p := tea.NewProgram(model, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		return fmt.Errorf("running dashboard: %w", err)
	}

	return nil
}

func runTextDashboard(ctx context.Context) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	defer cancel()

	for {
		// Clear screen
		fmt.Print("\033[2J\033[H")

		output.Bold.Println("⎈ kube-scout dashboard (text mode)")
		if dashboardNamespace != "" {
			fmt.Printf("  namespace: %s\n", dashboardNamespace)
		}
		fmt.Println()

		// Pods
		pods, err := clientset.CoreV1().Pods(dashboardNamespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			output.Red.Printf("  Error listing pods: %v\n", err)
		} else {
			output.Bold.Println("Pods")
			w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "  NAMESPACE\tNAME\tREADY\tSTATUS\tRESTARTS\tAGE")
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
				fmt.Fprintf(w, "  %s\t%s\t%d/%d\t%s\t%d\t%s\n",
					pod.Namespace, pod.Name, ready, total,
					output.ColoredStatus(status), restarts, formatAge(age))
			}
			w.Flush()
		}

		// Events
		fmt.Println()
		events, err := clientset.CoreV1().Events(dashboardNamespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			output.Red.Printf("  Error listing events: %v\n", err)
		} else {
			output.Bold.Println("Recent Events (last 10)")
			shown := 0
			for i := len(events.Items) - 1; i >= 0 && shown < 10; i-- {
				event := events.Items[i]
				typeColor := output.Green
				if event.Type == "Warning" {
					typeColor = output.Yellow
				}
				eventTime := event.LastTimestamp.Time
				if eventTime.IsZero() {
					eventTime = event.CreationTimestamp.Time
				}
				msg := event.Message
				if len(msg) > 70 {
					msg = msg[:67] + "..."
				}
				fmt.Printf("  %s [%s] %s/%s: %s\n",
					formatAge(time.Since(eventTime)),
					typeColor.Sprint(event.Type),
					event.InvolvedObject.Kind, event.InvolvedObject.Name,
					msg)
				shown++
			}
		}

		fmt.Printf("\nRefreshing every %ds — Ctrl+C to quit\n", dashboardInterval)

		select {
		case <-ctx.Done():
			fmt.Println("\nGoodbye!")
			return nil
		case <-time.After(time.Duration(dashboardInterval) * time.Second):
		}
	}
}

