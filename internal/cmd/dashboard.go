package cmd

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/tomh/kube-scout/internal/kube"
	"github.com/tomh/kube-scout/internal/tui"
)

var dashboardNamespace string

var dashboardCmd = &cobra.Command{
	Use:   "dashboard",
	Short: "Launch the live TUI dashboard",
	Long:  "Full-screen terminal dashboard showing pods, events, and health status with live updates.",
	RunE:  runDashboard,
}

func init() {
	dashboardCmd.Flags().StringVarP(&dashboardNamespace, "namespace", "n", "", "namespace to monitor (default: all namespaces)")
	rootCmd.AddCommand(dashboardCmd)
}

func runDashboard(cmd *cobra.Command, args []string) error {
	clientset, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	model := tui.NewModel(clientset, dashboardNamespace)
	p := tea.NewProgram(model, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		return fmt.Errorf("running dashboard: %w", err)
	}

	return nil
}
