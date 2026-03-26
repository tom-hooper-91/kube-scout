package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/controller"
	"github.com/tomh/kube-scout/internal/kube"
	"github.com/tomh/kube-scout/internal/output"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var healthCheckGVR = schema.GroupVersionResource{
	Group:    "scout.io",
	Version:  "v1alpha1",
	Resource: "healthchecks",
}

// --- controller run ---
var controllerCmd = &cobra.Command{
	Use:   "controller",
	Short: "Run the HealthCheck controller",
	Long:  "Start the controller that watches HealthCheck custom resources and updates their status.",
	RunE:  runController,
}

func init() {
	rootCmd.AddCommand(controllerCmd)
	rootCmd.AddCommand(healthchecksCmd)
}

func runController(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return err
	}

	config, err := kube.BuildRestConfig(kubeconfig)
	if err != nil {
		return err
	}
	dynClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return fmt.Errorf("creating dynamic client: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	ctrl := controller.NewController(clientset, dynClient, func(format string, args ...interface{}) {
		fmt.Printf(format+"\n", args...)
	})

	return ctrl.Run(ctx)
}

// --- healthchecks list ---
var healthchecksCmd = &cobra.Command{
	Use:     "healthchecks",
	Aliases: []string{"hc"},
	Short:   "List HealthCheck custom resources",
	Long:    "Display all HealthCheck resources and their current status.",
	RunE:    runHealthchecks,
}

func runHealthchecks(cmd *cobra.Command, args []string) error {
	config, err := kube.BuildRestConfig(kubeconfig)
	if err != nil {
		return err
	}
	dynClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return fmt.Errorf("creating dynamic client: %w", err)
	}

	ctx := context.Background()
	list, err := dynClient.Resource(healthCheckGVR).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing healthchecks (is the CRD installed?): %w", err)
	}

	if len(list.Items) == 0 {
		fmt.Println("No HealthCheck resources found.")
		fmt.Println("Install the CRD:  kubectl apply -f deploy/healthcheck-crd.yaml")
		fmt.Println("Create checks:    kubectl apply -f deploy/sample-healthchecks.yaml")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tTARGET\tNAMESPACE\tHEALTHY\tSTATUS\tCHECKS")

	for _, item := range list.Items {
		name := item.GetName()

		spec, _ := item.Object["spec"].(map[string]interface{})
		target := getStr(spec, "targetDeployment")
		ns := getStr(spec, "namespace")

		status, _ := item.Object["status"].(map[string]interface{})
		healthy := getBool(status, "healthy")
		message := getStr(status, "message")
		checks := getInt(status, "checkCount")

		healthyStr := output.Red.Sprint("✗")
		if healthy {
			healthyStr = output.Green.Sprint("✓")
		}
		if message == "" {
			healthyStr = output.Yellow.Sprint("?")
			message = "pending first check"
		}

		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\n",
			name, target, ns, healthyStr, message, checks)
	}

	return w.Flush()
}

func getStr(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

func getBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	v, _ := m[key].(bool)
	return v
}

func getInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int64:
		return int(v)
	default:
		return 0
	}
}
