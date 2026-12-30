package provider

func cardNames(m map[string]SubscriptionQuota) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
