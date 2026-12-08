// Copyright (c) 2026, Choreo Labs LLC. (https://choreolabs.com).
//
// Choreo Labs licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wso2/agent-manager/agent-manager-service/clients/clientmocks"
	"github.com/wso2/agent-manager/agent-manager-service/clients/openchoreosvc/client"
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/repositories/repomocks"
	"github.com/wso2/agent-manager/agent-manager-service/spec"
)

// withConfigReads serves the reads the system-managed variable builders make: the caller's
// configurations, their rows per environment, and environment lookups by name.
func withConfigReads(h *bindingHarness, svc *agentConfigurationService) {
	svc.agentConfigRepo.(*repomocks.AgentConfigurationRepositoryMock).ListByAgentFunc = func(context.Context, string, string, string, int, int) ([]models.AgentConfiguration, error) {
		return h.bindings, nil
	}
	svc.envVariableRepo.(*repomocks.AgentEnvConfigVariableRepositoryMock).ListByConfigAndEnvFunc = func(_ context.Context, configUUID, envUUID uuid.UUID) ([]models.AgentEnvConfigVariable, error) {
		var rows []models.AgentEnvConfigVariable
		for _, row := range h.configRows[configUUID] {
			if row.EnvironmentUUID == envUUID {
				rows = append(rows, row)
			}
		}
		return rows, nil
	}
	svc.ocClient.(*clientmocks.OpenChoreoClientMock).GetEnvironmentFunc = func(_ context.Context, _, name string) (*models.EnvironmentResponse, error) {
		id := map[string]uuid.UUID{"development": abDevUUID, "production": abProdUUID}[name]
		return &models.EnvironmentResponse{UUID: id.String(), Name: name}, nil
	}
}

func TestBuildSystemManagedEnvVarsAgentBinding(t *testing.T) {
	h := newBindingHarness(t)
	h.existingBinding("finance", true)
	svc := h.service()
	withConfigReads(h, svc)

	vars, err := svc.BuildSystemManagedEnvVarsFromConfig(context.Background(), abCallerName, abOrg, abCallerProject, "production")
	require.NoError(t, err)
	assert.ElementsMatch(t, []client.EnvVar{
		{Key: "FINANCE_URL", Value: "http://gw-runtime:22893/finance-tracker"},
		{Key: "FINANCE_CARD_URL", Value: "http://gw-runtime:22893/finance-tracker/.well-known/agent-card.json"},
	}, vars)
}

func TestBuildSystemManagedEnvVarsAgentBindingNoGateway(t *testing.T) {
	h := newBindingHarness(t)
	h.existingBinding("finance", true)
	h.gateway = nil
	svc := h.service()
	withConfigReads(h, svc)

	vars, err := svc.BuildSystemManagedEnvVarsFromConfig(context.Background(), abCallerName, abOrg, abCallerProject, "production")
	require.NoError(t, err)
	assert.ElementsMatch(t, []client.EnvVar{{Key: "FINANCE_URL"}, {Key: "FINANCE_CARD_URL"}}, vars,
		"the variables stay defined, empty, as an unbound MCP connection's do")
}

func TestListUnresolvedAgentBindings(t *testing.T) {
	h := newBindingHarness(t)
	h.existingBinding("finance", true)
	h.existingBinding("dynamic-only", false)
	delete(h.endpoints, "production")
	svc := h.service()
	withConfigReads(h, svc)

	dev, err := svc.ListUnresolvedAgentBindings(context.Background(), abCallerName, abOrg, abCallerProject, "development")
	require.NoError(t, err)
	assert.Empty(t, dev)

	prod, err := svc.ListUnresolvedAgentBindings(context.Background(), abCallerName, abOrg, abCallerProject, "production")
	require.NoError(t, err)
	assert.Equal(t, map[string]struct{}{"finance": {}}, prod, "a dynamic-only binding never blocks a promotion")
}

func stubUnresolvedAgentBindings(t *testing.T, s *agentManagerService, unresolvedIn map[string][]string) {
	t.Helper()
	promoteConfigStub(t, s).UnresolvedAgentBindingsFunc = func(_ context.Context, _, _, _, envName string) (map[string]struct{}, error) {
		out := map[string]struct{}{}
		for _, name := range unresolvedIn[envName] {
			out[name] = struct{}{}
		}
		return out, nil
	}
}

func TestPromotionBlockedByExposedBindingTargetMissingInTarget(t *testing.T) {
	s, promoteCalled := promoteAgentTestFixture(t, []client.EnvVar{{Key: "AMP_AGENTID_CLIENT_ID", Value: "staging-client-id"}}, nil)
	stubUnresolvedAgentBindings(t, s, map[string][]string{"staging": {"finance"}})

	err := s.PromoteAgent(tierGrantedCtx(t), "acme", "proj1", "my-agent", &spec.PromoteAgentRequest{
		SourceEnvironment: "dev",
		TargetEnvironment: "staging",
	})

	ve := requireBriefPromotionBlock(t, err)
	assert.Equal(t, `Promotion blocked: agent binding finance is not deployed in "staging"`, ve.Message)
	assert.Contains(t, ve.Reason, "stop exposing it as environment variables")
	assert.False(t, *promoteCalled)
}

func TestPromotionAllowedWhenSourceAlsoUnresolved(t *testing.T) {
	s, promoteCalled := promoteAgentTestFixture(t, []client.EnvVar{{Key: "AMP_AGENTID_CLIENT_ID", Value: "staging-client-id"}}, nil)
	stubUnresolvedAgentBindings(t, s, map[string][]string{"dev": {"finance"}, "staging": {"finance"}})

	err := s.PromoteAgent(tierGrantedCtx(t), "acme", "proj1", "my-agent", &spec.PromoteAgentRequest{
		SourceEnvironment: "dev",
		TargetEnvironment: "staging",
	})
	require.NoError(t, err)
	assert.True(t, *promoteCalled)
}

// Deploy keeps a platform-managed variable only if its key is system-managed
// (getSystemManagedEnvVars), so an exposed binding's variables must count as system-managed.
func TestSystemManagedKeysIncludeExposedBinding(t *testing.T) {
	h := newBindingHarness(t)
	h.existingBinding("finance", true)
	h.existingBinding("dynamic-only", false)
	svc := h.service()
	withConfigReads(h, svc)

	keys, err := svc.ListSystemManagedEnvVarKeys(context.Background(), abCallerName, abOrg, abCallerProject, "development")
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"FINANCE_URL": true, "FINANCE_CARD_URL": true}, keys)
}
