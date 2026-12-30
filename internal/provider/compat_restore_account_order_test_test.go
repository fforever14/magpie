package provider

func loginRoutingUsers(p *Provider) []string {
	out := []string{p.Account.User}
	for _, q := range p.AlsoOn() {
		out = append(out, q.Account.User)
	}
	return out
}
