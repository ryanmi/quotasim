// Package catalog loads and validates quotasim catalog and workload documents.
// It deliberately contains no pricing, assignment, or other business computation.
package catalog

// Plans is the root document of plans.yaml.
type Plans struct {
	Plans []Plan `json:"plans"`
}

// Plan is a purchasable subscription or pay-as-you-go plan.
type Plan struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Vendor        string  `json:"vendor"`
	PriceUSDMonth float64 `json:"price_usd_month"`
	Meter         *Meter  `json:"meter"`
	Overage       string  `json:"overage"`
	SourceURL     string  `json:"source_url"`
	VerifiedAt    string  `json:"verified_at"`
}

// Meter holds the window limits of a metered plan.
type Meter struct {
	Limits []Limit `json:"limits"`
}

// Limit is a percentage cap on one meter window.
type Limit struct {
	Span     string  `json:"span"`
	LimitPct float64 `json:"limit_pct"`
}

// Models is the root document of models.yaml.
type Models struct {
	Models []Model `json:"models"`
}

// Model is a chat model independent of how it is sold.
type Model struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Vendor      string `json:"vendor"`
	Context     int64  `json:"context"`
	OpenWeights bool   `json:"open_weights"`
	Family      string `json:"family"`
	ReleaseDate string `json:"release_date"`
}

// Offerings is the root document of offerings YAML files.
type Offerings struct {
	Offerings []Offering `json:"offerings"`
}

// Offering is a model as sold under a specific plan.
type Offering struct {
	ID              string        `json:"id"`
	Model           string        `json:"model"`
	Plan            string        `json:"plan"`
	Provider        string        `json:"provider"`
	ProviderModelID string        `json:"provider_model_id"`
	Variant         string        `json:"variant"`
	PriceSchedule   PriceSchedule `json:"price_schedule"`
	AllowanceUSD    *float64      `json:"allowance_usd"`
	Promo           bool          `json:"promo"`
	TrainOnData     bool          `json:"train_on_data"`
	Contributor     bool          `json:"contributor"`
	SourceURL       string        `json:"source_url"`
	VerifiedAt      string        `json:"verified_at"`
	EffectiveUntil  *string       `json:"effective_until"`
	Notes           string        `json:"notes"`
}

// PriceSchedule is base token prices plus UTC multiplier windows.
type PriceSchedule struct {
	Base    TokenPrices   `json:"base"`
	Windows []PriceWindow `json:"windows"`
}

// TokenPrices are USD prices per 1M tokens. CacheRead is null when unknown;
// null means the input price is used at compute time.
type TokenPrices struct {
	Input     float64  `json:"input"`
	CacheRead *float64 `json:"cache_read"`
	Output    float64  `json:"output"`
}

// PriceWindow multiplies all token prices in a weekly UTC range.
type PriceWindow struct {
	Days       []string `json:"days"`
	Start      string   `json:"start"`
	End        string   `json:"end"`
	Multiplier float64  `json:"multiplier"`
}

// Quality is the root document of quality.yaml.
type Quality struct {
	Benchmark Benchmark             `json:"benchmark"`
	Bands     []Band                `json:"bands"`
	Evidence  map[string][]Evidence `json:"evidence"`
}

// Benchmark identifies the selected quality benchmark.
type Benchmark struct {
	ID         string `json:"id"`
	Version    string `json:"version"`
	SourceURL  string `json:"source_url"`
	MeasuredAt string `json:"measured_at"`
}

// Band is a quality tier with an inclusive minimum score.
type Band struct {
	ID  string  `json:"id"`
	Min float64 `json:"min"`
}

// Evidence is one benchmark score record for a model variant.
type Evidence struct {
	Variant          string  `json:"variant"`
	BenchmarkModelID string  `json:"benchmark_model_id"`
	Harness          string  `json:"harness"`
	Score            float64 `json:"score"`
	Source           string  `json:"source"`
	SourceURL        string  `json:"source_url"`
	MeasuredAt       string  `json:"measured_at"`
	Match            string  `json:"match"`
	Selected         bool    `json:"selected"`
}

// Workload is the root document of workload.yaml.
type Workload struct {
	Version     int             `json:"version"`
	TimeProfile TimeProfile     `json:"time_profile"`
	Tasks       []Task          `json:"tasks"`
	Quality     WorkloadQuality `json:"quality"`
	Peaks       *Peaks          `json:"peaks,omitempty"`
}

// TimeProfile describes active hours in an IANA timezone.
type TimeProfile struct {
	Timezone    string        `json:"timezone"`
	ActiveHours []ActiveHours `json:"active_hours"`
}

// ActiveHours is a weekly active interval; start is inclusive, end exclusive.
type ActiveHours struct {
	Days  []string `json:"days"`
	Start string   `json:"start"`
	End   string   `json:"end"`
}

// Task is one class of work in a workload.
type Task struct {
	Name         string  `json:"name"`
	PerMonth     int     `json:"per_month"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CacheHitRate float64 `json:"cache_hit_rate"`
	QualityFloor string  `json:"quality_floor"`
}

// WorkloadQuality pins the benchmark version and accepted evidence sources.
type WorkloadQuality struct {
	Benchmark     string   `json:"benchmark"`
	AcceptSources []string `json:"accept_sources"`
}

// Peaks holds optional counts for the busiest 5-hour block and busiest week.
type Peaks struct {
	FiveHours map[string]int `json:"five_hours"`
	Week      map[string]int `json:"week"`
}
