package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

var healthCheckGVR = schema.GroupVersionResource{
	Group:    "scout.io",
	Version:  "v1alpha1",
	Resource: "healthchecks",
}

// HealthCheckSpec mirrors the CRD spec.
type HealthCheckSpec struct {
	TargetDeployment string `json:"targetDeployment"`
	Namespace        string `json:"namespace"`
	IntervalSeconds  int    `json:"intervalSeconds"`
	MinReady         int    `json:"minReady"`
}

// HealthCheckStatus mirrors the CRD status.
type HealthCheckStatus struct {
	Healthy         bool   `json:"healthy"`
	Message         string `json:"message"`
	LastCheckTime   string `json:"lastCheckTime"`
	ReadyReplicas   int32  `json:"readyReplicas"`
	DesiredReplicas int32  `json:"desiredReplicas"`
	CheckCount      int    `json:"checkCount"`
}

// Controller watches HealthCheck CRs and reconciles them.
type Controller struct {
	clientset     *kubernetes.Clientset
	dynamicClient dynamic.Interface
	logFunc       func(format string, args ...interface{})
}

// NewController creates a new HealthCheck controller.
func NewController(clientset *kubernetes.Clientset, dynamicClient dynamic.Interface, logFunc func(string, ...interface{})) *Controller {
	return &Controller{
		clientset:     clientset,
		dynamicClient: dynamicClient,
		logFunc:       logFunc,
	}
}

// Run starts the controller reconciliation loop.
func (c *Controller) Run(ctx context.Context) error {
	c.logFunc("Starting HealthCheck controller...")

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	// Initial reconcile
	c.reconcileAll(ctx)

	for {
		select {
		case <-ctx.Done():
			c.logFunc("Controller shutting down")
			return nil
		case <-ticker.C:
			c.reconcileAll(ctx)
		}
	}
}

func (c *Controller) reconcileAll(ctx context.Context) {
	list, err := c.dynamicClient.Resource(healthCheckGVR).List(ctx, metav1.ListOptions{})
	if err != nil {
		c.logFunc("Error listing HealthChecks: %v", err)
		return
	}

	for _, item := range list.Items {
		c.reconcileOne(ctx, &item)
	}
}

func (c *Controller) reconcileOne(ctx context.Context, hc *unstructured.Unstructured) {
	name := hc.GetName()

	// Extract spec
	spec, err := extractSpec(hc)
	if err != nil {
		c.logFunc("[%s] Error extracting spec: %v", name, err)
		return
	}

	// Check if it's time to run (based on interval)
	status, _ := extractStatus(hc)
	if status.LastCheckTime != "" {
		lastCheck, err := time.Parse(time.RFC3339, status.LastCheckTime)
		if err == nil {
			elapsed := time.Since(lastCheck)
			if elapsed < time.Duration(spec.IntervalSeconds)*time.Second {
				return // Not time yet
			}
		}
	}

	// Check the deployment
	deployment, err := c.clientset.AppsV1().Deployments(spec.Namespace).Get(ctx, spec.TargetDeployment, metav1.GetOptions{})
	if err != nil {
		c.updateStatus(ctx, hc, HealthCheckStatus{
			Healthy:       false,
			Message:       fmt.Sprintf("deployment not found: %v", err),
			LastCheckTime: time.Now().UTC().Format(time.RFC3339),
			CheckCount:    status.CheckCount + 1,
		})
		c.logFunc("[%s] ✗ deployment %s/%s not found", name, spec.Namespace, spec.TargetDeployment)
		return
	}

	desired := int32(0)
	if deployment.Spec.Replicas != nil {
		desired = *deployment.Spec.Replicas
	}
	ready := deployment.Status.ReadyReplicas
	healthy := ready >= int32(spec.MinReady) && ready > 0

	msg := fmt.Sprintf("%d/%d ready (min: %d)", ready, desired, spec.MinReady)
	if healthy {
		c.logFunc("[%s] ✓ %s/%s — %s", name, spec.Namespace, spec.TargetDeployment, msg)
	} else {
		c.logFunc("[%s] ✗ %s/%s — %s", name, spec.Namespace, spec.TargetDeployment, msg)
	}

	c.updateStatus(ctx, hc, HealthCheckStatus{
		Healthy:         healthy,
		Message:         msg,
		LastCheckTime:   time.Now().UTC().Format(time.RFC3339),
		ReadyReplicas:   ready,
		DesiredReplicas: desired,
		CheckCount:      status.CheckCount + 1,
	})
}

func (c *Controller) updateStatus(ctx context.Context, hc *unstructured.Unstructured, status HealthCheckStatus) {
	patch := map[string]interface{}{
		"status": status,
	}
	patchBytes, err := json.Marshal(patch)
	if err != nil {
		c.logFunc("Error marshalling status patch: %v", err)
		return
	}

	_, err = c.dynamicClient.Resource(healthCheckGVR).Patch(
		ctx, hc.GetName(), types.MergePatchType, patchBytes,
		metav1.PatchOptions{}, "status",
	)
	if err != nil {
		c.logFunc("Error updating status for %s: %v", hc.GetName(), err)
	}
}

func extractSpec(hc *unstructured.Unstructured) (HealthCheckSpec, error) {
	var spec HealthCheckSpec
	specRaw, ok := hc.Object["spec"]
	if !ok {
		return spec, fmt.Errorf("no spec found")
	}
	data, err := json.Marshal(specRaw)
	if err != nil {
		return spec, err
	}
	err = json.Unmarshal(data, &spec)
	if spec.IntervalSeconds == 0 {
		spec.IntervalSeconds = 30
	}
	if spec.MinReady == 0 {
		spec.MinReady = 1
	}
	return spec, err
}

func extractStatus(hc *unstructured.Unstructured) (HealthCheckStatus, error) {
	var status HealthCheckStatus
	statusRaw, ok := hc.Object["status"]
	if !ok {
		return status, nil
	}
	data, err := json.Marshal(statusRaw)
	if err != nil {
		return status, err
	}
	err = json.Unmarshal(data, &status)
	return status, err
}
