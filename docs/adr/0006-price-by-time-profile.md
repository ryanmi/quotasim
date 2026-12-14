# Price by time profile, not a single peak or base price

Provider price windows differ and can invert the comparison: Go's DeepSeek peak falls inside an Asia workday but outside a UTC-7 workday, while Ollama's peak window is roughly the opposite. A single price would misrank plans. v0.1 therefore stores a **Price schedule** per offering (base token prices plus UTC windows with multipliers) and a **Time profile** per workload (timezone plus active hours), and computes time-weighted list cost from the overlap. It does not simulate task timing; that is the separate job of the Peak scenario for quota windows. Output states the assumed profile and the share of usage in each window.

Considered: a peak-price default (conservative but overstates off-peak plans); a base-price default (understates peak plans); a manually entered effective price (simple but loses provenance and cannot be shared through the catalog).
