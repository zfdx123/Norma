package noa

import "fmt"

// TierConfig controls multi-tier consolidation.
type TierConfig struct {
	Enabled bool
	// MaxTier is the terminal level, 2 or 3 (default 3). It is not an extension
	// point — the tier rule prompts are hand-written per tier and stop at 3.
	// It exists as a TEST lever: reaching the terminal-tier guard at MaxTier=3
	// needs ~100 compressions of synthetic conversation, at MaxTier=2 about ten.
	MaxTier Tier
	// Tier2Trigger is how many active tier-1 blocks trigger a tier-2 nudge.
	Tier2Trigger int
	// Tier3Trigger is how many active tier-2 blocks trigger a tier-3 nudge.
	Tier3Trigger int
}

// NudgeConfig paces how often the model is asked to compress.
type NudgeConfig struct {
	// MaxContextLimitPct is the bottom of the pressure band.
	MaxContextLimitPct float64
	// MinContextLimitPct is both the first-sight floor and the usage floor for
	// count-based tier triggers.
	MinContextLimitPct float64
	// EmergencyThresholdPct is where the voice turns urgent.
	EmergencyThresholdPct float64

	// GrowthRatio/Floor/Cap derive the adaptive growth unit from the window.
	// The clamp band must have width, or GrowthRatio cannot affect the result
	// and the pacing silently becomes a constant — which is what turned the
	// "adaptive" growth into 50000 tokens for a 40K window as well as a 400K
	// one (50K, 50K for floor and cap). Floor and cap only bound the extremes:
	// with the defaults the ratio binds from 25K to 125K, the cap above it, and
	// the floor below.
	GrowthRatio float64
	GrowthFloor int
	GrowthCap   int

	// MinGrowthFloor and MinGrowthRatio derive the cadence gate: how much the
	// context must grow before another nudge is warranted.
	//
	// The gate is what suppression release waits for (NudgeGrowthFloor), and
	// suppression engages inside the pressure band, so the gate must be small
	// relative to the window. At 45% of a growth unit that is itself 40% of the
	// window it comes out at 18% — comfortably inside the room the pressure
	// band leaves before overflow — and smaller wherever the cap binds. An
	// absolute floor sized for a 200K window (20K, half a 40K window) is not,
	// because suppression could then never lift before the context filled.
	MinGrowthFloor int
	MinGrowthRatio float64

	// Tier2GrowthMultiplier scales the adaptive growth into the pending-token
	// threshold for tier 2 and 3.
	Tier2GrowthMultiplier float64

	// MinPressureBenefitTokens is the minimum reclaimable amount worth spending a
	// turn on while under pressure. nil means max(5000, round(limit*0.01)).
	MinPressureBenefitTokens *int
}

// TruncateConfig controls the mechanical last resort.
type TruncateConfig struct {
	Threshold float64
}

// CompressConfig bounds what the model may submit.
type CompressConfig struct {
	// MinCompressRange is the per-batch character floor, applied atomically:
	// a batch below it is rejected whole. Block-boundary ranges are exempt —
	// tier 2/3 compress summaries, which are short by construction.
	MinCompressRange int
	MinSummaryLength int
	MaxSummaryLength int
}

// Config is the full knob set. DefaultConfig supplies values converged on
// upstream over months of production use; changing one is rarely a good idea.
type Config struct {
	ModelContextLimit int

	Tiers    TierConfig
	Nudge    NudgeConfig
	Truncate TruncateConfig
	Compress CompressConfig

	// ProtectedTools are hard-excluded from every compression range.
	ProtectedTools []string
	// IsToolProtected, when set, extends ProtectedTools with a host predicate.
	IsToolProtected func(toolName string) bool

	// PreserveRecentMessages and PreserveRecentTokens define the soft protected
	// zone at the tail of the conversation.
	PreserveRecentMessages int
	PreserveRecentTokens   int

	// MaxCompressAttempts is the consecutive failure/ignore limit before nudging
	// is suppressed. Suppression lifts once the context grows by growthFloor.
	MaxCompressAttempts int
}

// DefaultConfig returns the tuned defaults for a given context window.
func DefaultConfig(modelContextLimit int) Config {
	return Config{
		ModelContextLimit: modelContextLimit,
		Tiers: TierConfig{
			Enabled:      true,
			MaxTier:      3,
			Tier2Trigger: 5,
			Tier3Trigger: 10,
		},
		Nudge: NudgeConfig{
			MaxContextLimitPct:    0.75,
			MinContextLimitPct:    0.45,
			EmergencyThresholdPct: 0.95,
			GrowthRatio:           0.4,
			GrowthFloor:           10_000,
			GrowthCap:             50_000,
			MinGrowthFloor:        5_000,
			MinGrowthRatio:        0.45,
			Tier2GrowthMultiplier: 1.5,
		},
		Truncate: TruncateConfig{Threshold: 0.95},
		Compress: CompressConfig{
			MinCompressRange: 5_000,
			MinSummaryLength: 50,
			MaxSummaryLength: 20_000,
		},
		PreserveRecentMessages: 5,
		PreserveRecentTokens:   5_000,
		MaxCompressAttempts:    3,
	}
}

// ValidateConfig returns warnings, not errors: a questionable knob degrades
// behaviour but must never take down a session. Callers log and continue.
func ValidateConfig(c Config) []string {
	var w []string
	add := func(format string, args ...any) { w = append(w, fmt.Sprintf(format, args...)) }

	if c.ModelContextLimit <= 0 {
		add("ModelContextLimit must be positive, got %d", c.ModelContextLimit)
	}
	if c.Nudge.MinContextLimitPct > c.Nudge.MaxContextLimitPct {
		add("Nudge.MinContextLimitPct (%g) must not exceed MaxContextLimitPct (%g)",
			c.Nudge.MinContextLimitPct, c.Nudge.MaxContextLimitPct)
	}
	if c.Nudge.MaxContextLimitPct > c.Nudge.EmergencyThresholdPct {
		add("Nudge.MaxContextLimitPct (%g) must not exceed EmergencyThresholdPct (%g)",
			c.Nudge.MaxContextLimitPct, c.Nudge.EmergencyThresholdPct)
	}
	if c.Truncate.Threshold <= 0 || c.Truncate.Threshold > 1 {
		add("Truncate.Threshold must be in (0, 1], got %g", c.Truncate.Threshold)
	}
	if c.Tiers.Tier2Trigger < 1 {
		add("Tiers.Tier2Trigger must be >= 1, got %d", c.Tiers.Tier2Trigger)
	}
	if c.Tiers.Tier3Trigger <= c.Tiers.Tier2Trigger {
		add("Tiers.Tier3Trigger (%d) must exceed Tier2Trigger (%d)",
			c.Tiers.Tier3Trigger, c.Tiers.Tier2Trigger)
	}
	if c.Tiers.MaxTier != 2 && c.Tiers.MaxTier != 3 {
		add("Tiers.MaxTier must be 2 or 3, got %d — the tier rule prompts only cover up to 3",
			c.Tiers.MaxTier)
	}
	if c.Compress.MinSummaryLength >= c.Compress.MaxSummaryLength {
		add("Compress.MinSummaryLength (%d) must be below MaxSummaryLength (%d)",
			c.Compress.MinSummaryLength, c.Compress.MaxSummaryLength)
	}
	if c.Nudge.MinPressureBenefitTokens != nil && *c.Nudge.MinPressureBenefitTokens < 0 {
		add("Nudge.MinPressureBenefitTokens must be >= 0, got %d", *c.Nudge.MinPressureBenefitTokens)
	}
	if c.MaxCompressAttempts < 1 {
		add("MaxCompressAttempts must be >= 1, got %d", c.MaxCompressAttempts)
	}
	return w
}

// minPressureBenefit resolves the configured floor or its default.
func (c Config) minPressureBenefit() int {
	if c.Nudge.MinPressureBenefitTokens != nil {
		return *c.Nudge.MinPressureBenefitTokens
	}
	return max(5000, roundHalfUp(float64(c.ModelContextLimit)*0.01))
}
