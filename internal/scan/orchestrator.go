package scan

// Orchestrator is a minimal stub for the scan orchestrator.
type Orchestrator struct{}

func New() *Orchestrator { return &Orchestrator{} }

func (o *Orchestrator) Start(domain string) error {
	_ = domain
	// TODO: implement orchestration using queue, fleet, and tools
	return nil
}
