package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Namespace            string
	DeploymentName       string
	TargetCPUMilliPerPod float64

	PollInterval      time.Duration
	PredictionHorizon time.Duration
	QueryTimeout      time.Duration

	HistorySize int
	MinSamples  int

	EWMAAlpha        float64
	ReplicaTolerance float64

	ScaleUpCooldown        time.Duration
	ScaleDownCooldown      time.Duration
	ScaleDownStabilization time.Duration

	MaxScaleUpStep   int32
	MaxScaleDownStep int32
	MinReplicas      int32
	MaxReplicas      int32

	Timezone           string
	SeasonalityWeight  float64
	HolidayFactor      float64
	PreHolidayFactor   float64
	SeasonalityFactors [7][24]float64
	Holidays           []string
}

func Load() (Config, error) {
	cfg := Config{
		Namespace:            getEnvString("NAMESPACE", "default"),
		DeploymentName:       getEnvString("DEPLOYMENT_NAME", "my-web-app"),
		TargetCPUMilliPerPod: getEnvFloat("TARGET_CPU_MILLI_PER_POD", 80.0),

		PollInterval:      getEnvDuration("POLL_INTERVAL", 30*time.Second),
		PredictionHorizon: getEnvDuration("PREDICTION_HORIZON", 2*time.Minute),
		QueryTimeout:      getEnvDuration("QUERY_TIMEOUT", 10*time.Second),

		HistorySize: getEnvInt("HISTORY_SIZE", 24),
		MinSamples:  getEnvInt("MIN_SAMPLES", 6),

		EWMAAlpha:        getEnvFloat("EWMA_ALPHA", 0.35),
		ReplicaTolerance: getEnvFloat("REPLICA_TOLERANCE", 0.10),

		ScaleUpCooldown:        getEnvDuration("SCALE_UP_COOLDOWN", 1*time.Minute),
		ScaleDownCooldown:      getEnvDuration("SCALE_DOWN_COOLDOWN", 5*time.Minute),
		ScaleDownStabilization: getEnvDuration("SCALE_DOWN_STABILIZATION", 5*time.Minute),

		MaxScaleUpStep:   int32(getEnvInt("MAX_SCALE_UP_STEP", 2)),
		MaxScaleDownStep: int32(getEnvInt("MAX_SCALE_DOWN_STEP", 1)),
		MinReplicas:      int32(getEnvInt("MIN_REPLICAS", 1)),
		MaxReplicas:      int32(getEnvInt("MAX_REPLICAS", 10)),

		Timezone:          getEnvString("TIMEZONE", "UTC"),
		SeasonalityWeight: getEnvFloat("SEASONALITY_WEIGHT", 0.40),
		HolidayFactor:     getEnvFloat("HOLIDAY_FACTOR", 1.15),
		PreHolidayFactor:  getEnvFloat("PRE_HOLIDAY_FACTOR", 1.10),
		Holidays:          parseCSVEnv("HOLIDAYS"),
	}

	factors, err := parseSeasonalityFactorsEnv("SEASONALITY_FACTORS_JSON")
	if err != nil {
		return Config{}, fmt.Errorf("parse seasonality factors: %w", err)
	}
	cfg.SeasonalityFactors = factors

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	switch {
	case c.Namespace == "":
		return fmt.Errorf("NAMESPACE is empty")
	case c.DeploymentName == "":
		return fmt.Errorf("DEPLOYMENT_NAME is empty")
	case c.TargetCPUMilliPerPod <= 0:
		return fmt.Errorf("TARGET_CPU_MILLI_PER_POD must be > 0")
	case c.PollInterval <= 0:
		return fmt.Errorf("POLL_INTERVAL must be > 0")
	case c.PredictionHorizon <= 0:
		return fmt.Errorf("PREDICTION_HORIZON must be > 0")
	case c.QueryTimeout <= 0:
		return fmt.Errorf("QUERY_TIMEOUT must be > 0")
	case c.HistorySize < 2:
		return fmt.Errorf("HISTORY_SIZE must be >= 2")
	case c.MinSamples < 2:
		return fmt.Errorf("MIN_SAMPLES must be >= 2")
	case c.MinSamples > c.HistorySize:
		return fmt.Errorf("MIN_SAMPLES must be <= HISTORY_SIZE")
	case c.EWMAAlpha <= 0 || c.EWMAAlpha > 1:
		return fmt.Errorf("EWMA_ALPHA must be in (0, 1]")
	case c.ReplicaTolerance < 0:
		return fmt.Errorf("REPLICA_TOLERANCE must be >= 0")
	case c.MinReplicas < 1:
		return fmt.Errorf("MIN_REPLICAS must be >= 1")
	case c.MaxReplicas < c.MinReplicas:
		return fmt.Errorf("MAX_REPLICAS must be >= MIN_REPLICAS")
	case c.MaxScaleUpStep < 1:
		return fmt.Errorf("MAX_SCALE_UP_STEP must be >= 1")
	case c.MaxScaleDownStep < 1:
		return fmt.Errorf("MAX_SCALE_DOWN_STEP must be >= 1")
	case c.SeasonalityWeight < 0 || c.SeasonalityWeight > 1:
		return fmt.Errorf("SEASONALITY_WEIGHT must be in [0, 1]")
	case c.HolidayFactor <= 0:
		return fmt.Errorf("HOLIDAY_FACTOR must be > 0")
	case c.PreHolidayFactor <= 0:
		return fmt.Errorf("PRE_HOLIDAY_FACTOR must be > 0")
	}

	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("invalid TIMEZONE %q: %w", c.Timezone, err)
	}

	if err := validateHolidays(c.Holidays); err != nil {
		return err
	}

	if err := validateSeasonalityFactors(c.SeasonalityFactors); err != nil {
		return err
	}

	return nil
}

func validateHolidays(days []string) error {
	for _, d := range days {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return fmt.Errorf("invalid holiday date %q, expected YYYY-MM-DD", d)
		}
	}
	return nil
}

func validateSeasonalityFactors(factors [7][24]float64) error {
	nonZero := false

	for day := 0; day < 7; day++ {
		for hour := 0; hour < 24; hour++ {
			v := factors[day][hour]
			if v != 0 {
				nonZero = true
			}
			if v < 0 {
				return fmt.Errorf("seasonality factor[%d][%d] must be >= 0", day, hour)
			}
		}
	}

	// Нулевая матрица разрешена: controller.go подставит seasonality.DefaultFactors.
	_ = nonZero

	return nil
}

func parseSeasonalityFactorsEnv(key string) ([7][24]float64, error) {
	var out [7][24]float64

	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return out, nil
	}

	var parsed [][]float64
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return out, fmt.Errorf("invalid JSON: %w", err)
	}

	if len(parsed) != 7 {
		return out, fmt.Errorf("expected 7 rows, got %d", len(parsed))
	}

	for day := 0; day < 7; day++ {
		if len(parsed[day]) != 24 {
			return out, fmt.Errorf("row %d: expected 24 columns, got %d", day, len(parsed[day]))
		}
		for hour := 0; hour < 24; hour++ {
			out[day][hour] = parsed[day][hour]
		}
	}

	return out, nil
}

func parseCSVEnv(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))

	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v != "" {
			out = append(out, v)
		}
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

func getEnvString(key, def string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	return v
}

func getEnvInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}

	parsed, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return parsed
}

func getEnvFloat(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}

	parsed, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return parsed
}

func getEnvDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}

	parsed, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return parsed
}
