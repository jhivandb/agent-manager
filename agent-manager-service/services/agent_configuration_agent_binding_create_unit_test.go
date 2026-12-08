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

	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

func bindRequest(expose bool) models.CreateAgentBindingRequest {
	return models.CreateAgentBindingRequest{
		Name:        "finance-tracker",
		Target:      models.AgentBindingTarget{ProjectName: abTargetProject, AgentName: abTargetName},
		ExposeAsEnv: expose,
	}
}

func createBinding(t *testing.T, h *bindingHarness, req models.CreateAgentBindingRequest) (*models.AgentBindingResponse, error) {
	t.Helper()
	return h.service().CreateAgentBinding(context.Background(), abOrg, abCallerProject, abCallerName, req)
}

func TestCreateAgentBindingDynamicOnly(t *testing.T) {
	h := newBindingHarness(t)
	resp, err := createBinding(t, h, bindRequest(false))
	require.NoError(t, err)

	require.Len(t, h.created, 1)
	assert.Equal(t, models.AgentConfigTypeIDAgent, h.created[0].TypeID)
	require.Len(t, h.targets, 1)
	assert.Equal(t, abTargetUUID, h.targets[0].TargetAgentUUID)
	assert.False(t, h.targets[0].ExposeAsEnv)
	assert.Empty(t, h.varRows, "a dynamic-only binding writes no variables")
	assert.Empty(t, h.calls, "a dynamic-only binding changes nothing in the caller")

	assert.False(t, resp.ExposeAsEnv)
	assert.Equal(t, "Finance Tracker", resp.Target.DisplayName)
	require.Len(t, resp.Environments, 2)
	assert.Equal(t, "development", resp.Environments[0].Name)
	assert.Equal(t, "resolved", resp.Environments[0].Status)
	assert.Equal(t, "production", resp.Environments[1].Name)
}

func TestCreateAgentBindingExposedPlatformCaller(t *testing.T) {
	h := newBindingHarness(t)
	resp, err := createBinding(t, h, bindRequest(true))
	require.NoError(t, err)

	require.Len(t, h.varRows, 4, "url and cardurl in development and production")
	for _, row := range h.varRows {
		assert.Contains(t, []uuid.UUID{abDevUUID, abProdUUID}, row.EnvironmentUUID)
		assert.Empty(t, row.SecretReference)
	}

	want := map[string]string{
		"FINANCE_TRACKER_URL":      "http://gw-runtime:22893/finance-tracker",
		"FINANCE_TRACKER_CARD_URL": "http://gw-runtime:22893/finance-tracker/.well-known/agent-card.json",
	}
	rb := h.callsOf("rb-update")
	require.Len(t, rb, 2)
	assert.ElementsMatch(t, []string{"development", "production"}, []string{rb[0].env, rb[1].env})
	assert.Equal(t, want, rb[0].vars)
	comp := h.callsOf("comp-update")
	require.Len(t, comp, 1, "only the first environment seeds the Component")
	assert.Equal(t, want, comp[0].vars)

	assert.True(t, resp.ExposeAsEnv)
	assert.ElementsMatch(t, []models.EnvironmentVariableConfig{
		{Key: "url", Name: "FINANCE_TRACKER_URL"},
		{Key: "cardurl", Name: "FINANCE_TRACKER_CARD_URL"},
	}, resp.EnvironmentVariables)
}

func TestCreateAgentBindingExternalCaller(t *testing.T) {
	h := newBindingHarness(t)
	h.caller.Provisioning.Type = string(utils.ExternalAgent)
	resp, err := createBinding(t, h, bindRequest(true))
	require.NoError(t, err)

	assert.Empty(t, h.calls, "an external caller has no workload to patch")
	require.Len(t, resp.Environments, 2)
	assert.Equal(t, "https://gw.example.com/finance-tracker", resp.Environments[0].URL)
	assert.Equal(t, "https://gw.example.com/finance-tracker/.well-known/agent-card.json", resp.Environments[0].CardURL)
}

func TestCreateAgentBindingRejectsSelf(t *testing.T) {
	h := newBindingHarness(t)
	req := bindRequest(false)
	req.Target = models.AgentBindingTarget{ProjectName: abCallerProject, AgentName: abCallerName}
	_, err := createBinding(t, h, req)
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Empty(t, h.created)
}

func TestCreateAgentBindingRejectsNonA2A(t *testing.T) {
	h := newBindingHarness(t)
	h.target.Type = models.AgentType{SubType: "chat-api"}
	_, err := createBinding(t, h, bindRequest(false))
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Contains(t, err.Error(), "not an A2A agent")
}

func TestCreateAgentBindingTargetNotFound(t *testing.T) {
	h := newBindingHarness(t)
	h.target = nil
	_, err := createBinding(t, h, bindRequest(false))
	require.ErrorIs(t, err, utils.ErrTargetAgentNotFound)
}

func TestCreateAgentBindingRejectsAPIKeyTarget(t *testing.T) {
	h := newBindingHarness(t)
	h.endpoints["production"] = &models.AgentConfig{EnableApiKeySecurity: true}
	_, err := createBinding(t, h, bindRequest(false))
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Contains(t, err.Error(), "finance-tracker must use OAuth security with the environment's identity provider in production")
	assert.Empty(t, h.created)
}

func TestCreateAgentBindingRejectsDuplicatePair(t *testing.T) {
	h := newBindingHarness(t)
	h.existingBinding("finance", false)
	_, err := createBinding(t, h, bindRequest(false))
	require.ErrorIs(t, err, utils.ErrAgentConfigAlreadyExists)
	assert.Empty(t, h.created)
}

func TestCreateAgentBindingRejectsVarClash(t *testing.T) {
	h := newBindingHarness(t)
	h.agentVars = []models.AgentEnvConfigVariable{{ConfigUUID: uuid.New(), VariableName: "FINANCE_TRACKER_URL"}}
	_, err := createBinding(t, h, bindRequest(true))
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Contains(t, err.Error(), "FINANCE_TRACKER_URL")
	assert.Empty(t, h.calls)
}

func TestCreateAgentBindingTargetPipelineDiffers(t *testing.T) {
	h := newBindingHarness(t)
	delete(h.endpoints, "production") // the target has never been deployed to production
	resp, err := createBinding(t, h, bindRequest(true))
	require.NoError(t, err)

	require.Len(t, resp.Environments, 2)
	prod := resp.Environments[1]
	assert.Equal(t, "targetNotDeployed", prod.Status)
	assert.Equal(t, "http://gw-runtime:22893/finance-tracker", prod.URL, "the address is known before the target deploys")
	assert.Len(t, h.callsOf("rb-update"), 2)
}

func TestCreateRefusesAgentTypeOnGenericPath(t *testing.T) {
	h := newBindingHarness(t)
	_, err := h.service().Create(context.Background(), abOrg, abCallerProject, abCallerName,
		models.CreateAgentModelConfigRequest{Name: "x", Type: models.AgentConfigTypeAgent}, "someone")
	require.ErrorIs(t, err, utils.ErrInvalidInput)
}
