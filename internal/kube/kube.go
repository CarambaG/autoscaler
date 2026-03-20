package kube

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/retry"
	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

func BuildConfig() (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}

	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		kubeconfig = filepath.Join(home, ".kube", "config")
	}

	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

func NewKubernetesClient(cfg *rest.Config) (*kubernetes.Clientset, error) {
	return kubernetes.NewForConfig(cfg)
}

func GetDeploymentSelector(ctx context.Context, client kubernetes.Interface, namespace, deploymentName string) (string, error) {
	dep, err := client.AppsV1().Deployments(namespace).Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		return "", err
	}

	if dep.Spec.Selector == nil {
		return "", errors.New("deployment selector is nil")
	}

	selector := metav1.FormatLabelSelector(dep.Spec.Selector)
	if selector == "" {
		return "", errors.New("deployment selector is empty")
	}

	return selector, nil
}

func GetCurrentCPU(ctx context.Context, metricsClient metricsclientset.Interface, namespace, selector string) (float64, error) {
	podMetrics, err := metricsClient.MetricsV1beta1().PodMetricses(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: selector,
	})
	if err != nil {
		return 0, err
	}

	if len(podMetrics.Items) == 0 {
		return 0, errors.New("no pod metrics returned")
	}

	var totalCPUMilli int64
	for _, pod := range podMetrics.Items {
		for _, container := range pod.Containers {
			totalCPUMilli += container.Usage.Cpu().MilliValue()
		}
	}

	return float64(totalCPUMilli), nil
}

func ScaleDeployment(ctx context.Context, client kubernetes.Interface, namespace, deploymentName string, replicas int32) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		scale, err := client.AppsV1().Deployments(namespace).GetScale(ctx, deploymentName, metav1.GetOptions{})
		if err != nil {
			return err
		}

		if scale.Spec.Replicas == replicas {
			return nil
		}

		scale.Spec.Replicas = replicas
		_, err = client.AppsV1().Deployments(namespace).UpdateScale(ctx, deploymentName, scale, metav1.UpdateOptions{})
		return err
	})
}
