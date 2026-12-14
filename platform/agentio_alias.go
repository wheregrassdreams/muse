package platform

import "github.com/wheregrassdreams/tarn/platform/agentio"

type ChatStreamRequest = agentio.ChatStreamRequest
type ChatResult = agentio.ChatResult
type ChatSink = agentio.ChatSink
type WebSearchItem = agentio.WebSearchItem
type WebSearchResponse = agentio.WebSearchResponse
type Provider = agentio.Provider
type ProviderClient = agentio.ProviderClient
type CurrentDocument = agentio.CurrentDocument
type AgentWorkspace = agentio.AgentWorkspace

func NewProvider() *Provider                              { return agentio.NewProvider() }
func NewProviderClient(service *Provider) *ProviderClient { return agentio.NewProviderClient(service) }
func NewAgentWorkspace(root string, current CurrentDocument) (*AgentWorkspace, error) {
	return agentio.NewAgentWorkspace(root, current)
}
