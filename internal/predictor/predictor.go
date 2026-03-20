package predictor

import (
	"errors"
	"math"
	"time"

	"Autoscaler/internal/history"
)

func PredictCPU(samples []history.Sample, horizon time.Duration, alpha float64) (float64, error) {
	if len(samples) < 2 {
		return 0, errors.New("not enough samples")
	}

	x := make([]float64, len(samples))
	y := make([]float64, len(samples))

	start := samples[0].At
	for i, s := range samples {
		x[i] = s.At.Sub(start).Seconds()
		y[i] = s.CPUm
	}

	y = ewma(y, alpha)
	futureX := samples[len(samples)-1].At.Sub(start).Seconds() + horizon.Seconds()

	prediction := weightedLinearRegression(x, y, futureX)
	if math.IsNaN(prediction) || math.IsInf(prediction, 0) {
		return y[len(y)-1], nil
	}
	if prediction < 0 {
		return 0, nil
	}

	return prediction, nil
}

func ewma(values []float64, alpha float64) []float64 {
	if len(values) == 0 {
		return nil
	}

	out := make([]float64, len(values))
	out[0] = values[0]

	for i := 1; i < len(values); i++ {
		out[i] = alpha*values[i] + (1-alpha)*out[i-1]
	}

	return out
}

func weightedLinearRegression(x, y []float64, futureX float64) float64 {
	n := len(x)
	if n == 0 || len(y) != n {
		return 0
	}
	if n == 1 {
		return y[0]
	}

	var sumW, sumWX, sumWY, sumWXY, sumWX2 float64

	for i := 0; i < n; i++ {
		w := 1.0
		if n > 1 {
			w = 1.0 + float64(i)/float64(n-1)
		}

		sumW += w
		sumWX += w * x[i]
		sumWY += w * y[i]
		sumWXY += w * x[i] * y[i]
		sumWX2 += w * x[i] * x[i]
	}

	denominator := sumW*sumWX2 - sumWX*sumWX
	if math.Abs(denominator) < 1e-9 {
		return y[n-1]
	}

	slope := (sumW*sumWXY - sumWX*sumWY) / denominator
	intercept := (sumWY - slope*sumWX) / sumW

	return slope*futureX + intercept
}
