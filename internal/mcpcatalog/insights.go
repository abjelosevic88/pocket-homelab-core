package mcpcatalog

// MCP app catalog, insights: Pocket Insights (the person's Pocket apps read together).
// Build (catalog.go) calls this in its own order, which is the order the tools are listed in.

func (b *builder) insights() {
	// Pocket Insights: fixed, approved measures over the person's linked apps; never SQL, never a
	// whole export. Insights answers only a connection the person allowed in Insights → AI, for the
	// apps and privacy tiers they chose (Tier A: details and record links; Tier B: totals of whole,
	// finished months, groups below a minimum size left out; Tier C: never). Amounts are minor units.
	b.read("insights", "status", "Check what Pocket Insights lets this AI connection see: whether the person switched AI on and allowed this connection (provider, where it runs, which apps and tiers), each measure with how it may be answered (details = Tier A, records and links; totals = Tier B, whole finished months only, small groups left out; unavailable, with why), the minimum group size, the months of data each app covers, and the link where the person changes it. Call this first; if AI is off, give the person the link instead of guessing numbers.", "/ai/status", "")
	measure := b.read("insights", "measure", "Answer one fixed Pocket Insights measure (measure = spend | income | car_cost | hours | invoiced | events | visits | forecast | unusual) for a range (from/to: YYYY-MM or YYYY-MM-DD; Tier B takes whole finished months only), split by group (month | category | payee | vehicle | kind | client | project | city | place | calendar, as pocket_insights_status lists per measure). filter = dim:value (Tier A only, e.g. category:Groceries). records = true lists the records behind a Tier A total, each with its url in its app (limit, at most 100). Every total splits into confirmed (counted once), unresolved (possible duplicates waiting for the person, never added in) and left_out (no date, another currency). The answer states the range it covers and links: record urls at Tier A, the aggregate view in Insights (view_url) at Tier B. Amounts are minor units of the answer's currency (12345 = 123.45).", "/ai/measure", "measure from to group filter records limit")
	q := measure.Schema["properties"].(Fields)["query"].(map[string]any)
	props := q["properties"].(Fields)
	props["measure"] = map[string]any{"type": "string", "enum": []string{"spend", "income", "car_cost", "hours", "invoiced", "events", "visits", "forecast", "unusual"}, "description": "The measure (pocket_insights_status lists them with their counting rules)."}
	props["from"] = map[string]any{"type": "string", "pattern": `^\d{4}-\d{2}(-\d{2})?$`, "description": "First month (YYYY-MM) or day (YYYY-MM-DD); leave out for the last 12 finished months."}
	props["to"] = map[string]any{"type": "string", "pattern": `^\d{4}-\d{2}(-\d{2})?$`, "description": "Last month (YYYY-MM) or day (YYYY-MM-DD), included."}
	props["group"] = map[string]any{"type": "string", "enum": []string{"", "month", "category", "payee", "vehicle", "kind", "client", "project", "city", "place", "calendar"}, "description": "Split the total by this; leave out for the total only."}
	props["filter"] = map[string]any{"type": "string", "maxLength": 120, "pattern": `^[a-z]+:.+$`, "description": "dim:value, Tier A only (category:Groceries, payee:Market, vehicle:Octavia, client:…)."}
	props["records"] = map[string]any{"type": "boolean", "description": "List the records behind the total (Tier A only)."}
	q["required"] = []string{"measure"}
	measure.Schema["required"] = []string{"query"}
	Compile(measure)
}
