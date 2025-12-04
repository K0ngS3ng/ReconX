package scan
package scan
package scan

// Orchestrator stub for managing distributed scan rounds.

type Orchestrator struct{}

func New() *Orchestrator { return &Orchestrator{} }

func (o *Orchestrator) Start(domain string) error {
    _ = domain
    // TODO: implement orchestration using queue, fleet, and tools
    return nil
}
