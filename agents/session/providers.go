package session

import "github.com/stubbedev/lys/agents/agentsapi"

// ProvidersChanged tells that the AI providers or their models are not as they
// were.
func (s *Service) ProvidersChanged() {
	s.all.publish("", s.now(), agentsapi.ProvidersChanged{})
}
