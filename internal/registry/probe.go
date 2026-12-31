package registry

// Resolve applies startup's DNS and exclusion checks to one selected server.
// A diagnostic must not look up unrelated hosts in the registry.
func (e ServerEntry) Resolve() error {
	return (&Registry{entries: []ServerEntry{e}}).Resolve()
}
