package controller

import (
	"Autoscaler/internal/calendar"
	"Autoscaler/internal/seasonality"
	"context"
	"log"
	"math"
	"time"

	"Autoscaler/internal/config"
	"Autoscaler/internal/history"
	"Autoscaler/internal/kube"
	"Autoscaler/internal/predictor"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

type Controller struct {
	kubeClient    kubernetes.Interface
	metricsClient metricsclientset.Interface
	cfg           config.Config
	selector      string

	cpuHistory *history.CPUHistory
	recHistory *history.RecommendationHistory

	seasonalityCfg seasonality.Config
	calendar       *calendar.StaticCalendar

	lastScaleUp   time.Time
	lastScaleDown time.Time
}

func New(
	ctx context.Context,
	kubeClient kubernetes.Interface,
	metricsClient metricsclientset.Interface,
	cfg config.Config,
) (*Controller, error) {
	selector, err := kube.GetDeploymentSelector(ctx, kubeClient, cfg.Namespace, cfg.DeploymentName)
	if err != nil {
		return nil, err
	}

	location := time.UTC
	if cfg.Timezone != "" {
		loc, err := time.LoadLocation(cfg.Timezone)
		if err != nil {
			return nil, err
		}
		location = loc
	}

	factors := cfg.SeasonalityFactors
	if isZeroFactorMatrix(factors) {
		factors = seasonality.DefaultFactors
	}

	seasonalityCfg := seasonality.Config{
		Timezone:          location,
		SeasonalityWeight: cfg.SeasonalityWeight,
		Factors:           factors,
		HolidayFactor:     cfg.HolidayFactor,
		PreHolidayFactor:  cfg.PreHolidayFactor,
	}

	var cal *calendar.StaticCalendar
	if len(cfg.Holidays) > 0 {
		cal = calendar.NewStaticCalendar(cfg.Holidays)
	}

	return &Controller{
		kubeClient:     kubeClient,
		metricsClient:  metricsClient,
		cfg:            cfg,
		selector:       selector,
		cpuHistory:     history.NewCPUHistory(cfg.HistorySize),
		recHistory:     history.NewRecommendationHistory(cfg.HistorySize),
		seasonalityCfg: seasonalityCfg,
		calendar:       cal,
	}, nil
}

func (c *Controller) Run(ctx context.Context) {
	c.reconcile(ctx)

	ticker := time.NewTicker(c.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("controller stopped")
			return
		case <-ticker.C:
			c.reconcile(ctx)
		}
	}
}

func (c *Controller) reconcile(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, c.cfg.QueryTimeout)
	defer cancel()

	now := time.Now()

	currentCPU, err := kube.GetCurrentCPU(ctx, c.metricsClient, c.cfg.Namespace, c.selector)
	if err != nil {
		log.Printf("skip iteration: get current cpu: %v", err)
		return
	}

	c.cpuHistory.Add(now, currentCPU)
	if c.cpuHistory.Len() < c.cfg.MinSamples {
		log.Printf("warming up: samples=%d/%d", c.cpuHistory.Len(), c.cfg.MinSamples)
		return
	}

	trendPrediction, err := predictor.PredictCPU(
		c.cpuHistory.Samples(),
		c.cfg.PredictionHorizon,
		c.cfg.EWMAAlpha,
	)
	if err != nil {
		log.Printf("skip iteration: predict cpu: %v", err)
		return
	}

	futureTime := now.Add(c.cfg.PredictionHorizon)
	seasonalFactor := seasonality.FactorAt(c.seasonalityCfg, c.calendar, futureTime)
	finalPrediction := seasonality.BlendPrediction(
		trendPrediction,
		seasonalFactor,
		c.seasonalityCfg.SeasonalityWeight,
	)

	if finalPrediction < 0 {
		finalPrediction = 0
	}

	scale, err := c.kubeClient.
		AppsV1().
		Deployments(c.cfg.Namespace).
		GetScale(ctx, c.cfg.DeploymentName, metav1.GetOptions{})
	if err != nil {
		log.Printf("skip iteration: get scale: %v", err)
		return
	}

	currentReplicas := scale.Spec.Replicas
	rawDesired := clampReplicas(
		int32(math.Ceil(finalPrediction/c.cfg.TargetCPUMilliPerPod)),
		c.cfg.MinReplicas,
		c.cfg.MaxReplicas,
	)

	c.recHistory.Add(now, rawDesired)
	desired := c.applyPolicies(now, currentReplicas, rawDesired, finalPrediction)

	log.Printf(
		"currentCPU=%.1fm trendPrediction=%.1fm seasonalFactor=%.2f finalPrediction=%.1fm currentReplicas=%d rawDesired=%d desired=%d",
		currentCPU,
		trendPrediction,
		seasonalFactor,
		finalPrediction,
		currentReplicas,
		rawDesired,
		desired,
	)

	if desired == currentReplicas {
		return
	}

	if err := kube.ScaleDeployment(ctx, c.kubeClient, c.cfg.Namespace, c.cfg.DeploymentName, desired); err != nil {
		log.Printf("scale deployment: %v", err)
		return
	}

	if desired > currentReplicas {
		c.lastScaleUp = now
		log.Printf("scaled up: %d -> %d", currentReplicas, desired)
		return
	}

	c.lastScaleDown = now
	log.Printf("scaled down: %d -> %d", currentReplicas, desired)
}

func (c *Controller) applyPolicies(
	now time.Time,
	currentReplicas int32,
	desiredReplicas int32,
	predictedCPU float64,
) int32 {
	if currentReplicas <= 0 {
		return clampReplicas(desiredReplicas, c.cfg.MinReplicas, c.cfg.MaxReplicas)
	}

	predictedReplicaLoad := predictedCPU / c.cfg.TargetCPUMilliPerPod
	relativeDiff := math.Abs(predictedReplicaLoad-float64(currentReplicas)) / float64(currentReplicas)
	if relativeDiff < c.cfg.ReplicaTolerance {
		return currentReplicas
	}

	effective := desiredReplicas

	switch {
	case desiredReplicas > currentReplicas:
		if !c.lastScaleUp.IsZero() && now.Sub(c.lastScaleUp) < c.cfg.ScaleUpCooldown {
			return currentReplicas
		}

		if step := effective - currentReplicas; step > c.cfg.MaxScaleUpStep {
			effective = currentReplicas + c.cfg.MaxScaleUpStep
		}

	case desiredReplicas < currentReplicas:
		effective = c.recHistory.MaxSince(
			now.Add(-c.cfg.ScaleDownStabilization),
			desiredReplicas,
		)

		if !c.lastScaleDown.IsZero() && now.Sub(c.lastScaleDown) < c.cfg.ScaleDownCooldown {
			return currentReplicas
		}

		if step := currentReplicas - effective; step > c.cfg.MaxScaleDownStep {
			effective = currentReplicas - c.cfg.MaxScaleDownStep
		}
	}

	return clampReplicas(effective, c.cfg.MinReplicas, c.cfg.MaxReplicas)
}

func clampReplicas(v, min, max int32) int32 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func isZeroFactorMatrix(factors [7][24]float64) bool {
	for i := 0; i < 7; i++ {
		for j := 0; j < 24; j++ {
			if factors[i][j] != 0 {
				return false
			}
		}
	}
	return true
}
