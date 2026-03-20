package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"Autoscaler/internal/config"
	"Autoscaler/internal/controller"
	"Autoscaler/internal/kube"

	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds | log.LUTC)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	restCfg, err := kube.BuildConfig()
	if err != nil {
		log.Fatalf("build kube config: %v", err)
	}

	kubeClient, err := kube.NewKubernetesClient(restCfg)
	if err != nil {
		log.Fatalf("create kubernetes client: %v", err)
	}

	metricsClient, err := metricsclientset.NewForConfig(restCfg)
	if err != nil {
		log.Fatalf("create metrics client: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctrl, err := controller.New(ctx, kubeClient, metricsClient, cfg)
	if err != nil {
		log.Fatalf("create controller: %v", err)
	}

	log.Printf(
		"starting predictive autoscaler namespace=%s deployment=%s",
		cfg.Namespace,
		cfg.DeploymentName,
	)

	ctrl.Run(ctx)
}
