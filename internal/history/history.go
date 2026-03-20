package history

import "time"

type Sample struct {
	At   time.Time
	CPUm float64
}

type CPUHistory struct {
	samples []Sample
	limit   int
}

func NewCPUHistory(limit int) *CPUHistory {
	return &CPUHistory{
		samples: make([]Sample, 0, limit),
		limit:   limit,
	}
}

func (h *CPUHistory) Add(at time.Time, cpu float64) {
	h.samples = append(h.samples, Sample{
		At:   at,
		CPUm: cpu,
	})

	if len(h.samples) > h.limit {
		h.samples = h.samples[len(h.samples)-h.limit:]
	}
}

func (h *CPUHistory) Len() int {
	return len(h.samples)
}

func (h *CPUHistory) Samples() []Sample {
	out := make([]Sample, len(h.samples))
	copy(out, h.samples)
	return out
}

type ReplicaRecommendation struct {
	At      time.Time
	Desired int32
}

type RecommendationHistory struct {
	items []ReplicaRecommendation
	limit int
}

func NewRecommendationHistory(limit int) *RecommendationHistory {
	return &RecommendationHistory{
		items: make([]ReplicaRecommendation, 0, limit),
		limit: limit,
	}
}

func (h *RecommendationHistory) Add(at time.Time, desired int32) {
	h.items = append(h.items, ReplicaRecommendation{
		At:      at,
		Desired: desired,
	})

	if len(h.items) > h.limit {
		h.items = h.items[len(h.items)-h.limit:]
	}
}

func (h *RecommendationHistory) MaxSince(since time.Time, fallback int32) int32 {
	maxDesired := fallback
	found := false

	for _, item := range h.items {
		if item.At.Before(since) {
			continue
		}
		if !found || item.Desired > maxDesired {
			maxDesired = item.Desired
			found = true
		}
	}

	if !found {
		return fallback
	}

	return maxDesired
}
