package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	"github.com/tomh/kube-scout/internal/output"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var (
	eventsNamespace   string
	eventsWarningOnly bool
)

var eventsCmd = &cobra.Command{
	Use:   "events",
	Short: "Show recent cluster events",
	Long:  "Display recent events, optionally filtered to warnings only.",
	RunE:  runEvents,
}

func init() {
	eventsCmd.Flags().StringVarP(&eventsNamespace, "namespace", "n", "", "namespace to show events from (default: all namespaces)")
	eventsCmd.Flags().BoolVar(&eventsWarningOnly, "warning-only", false, "show only warning events")
	rootCmd.AddCommand(eventsCmd)
}

func runEvents(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	ctx := context.Background()

	events, err := clientset.CoreV1().Events(eventsNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing events: %w", err)
	}

	if len(events.Items) == 0 {
		fmt.Println("No events found.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "AGE\tTYPE\tREASON\tOBJECT\tMESSAGE")

	shown := 0
	for _, event := range events.Items {
		if eventsWarningOnly && event.Type != "Warning" {
			continue
		}

		eventTime := event.LastTimestamp.Time
		if eventTime.IsZero() {
			eventTime = event.CreationTimestamp.Time
		}
		age := time.Since(eventTime).Round(time.Second)

		typeStr := event.Type
		if event.Type == "Warning" {
			typeStr = output.Yellow.Sprint("Warning")
		} else {
			typeStr = output.Green.Sprint("Normal")
		}

		object := fmt.Sprintf("%s/%s", event.InvolvedObject.Kind, event.InvolvedObject.Name)

		message := event.Message
		if len(message) > 80 {
			message = message[:77] + "..."
		}

		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			formatAge(age), typeStr, event.Reason, object, message)
		shown++
	}

	if shown == 0 {
		fmt.Println("No matching events found.")
		return nil
	}

	return w.Flush()
}
