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
	"gorm.io/gorm"

	"github.com/wso2/agent-manager/agent-manager-service/clients/clientmocks"
	"github.com/wso2/agent-manager/agent-manager-service/clients/openchoreosvc/client"
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/repositories/repomocks"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

// withStoredConfig makes GetByUUID return cfg (any type) for its UUID.
func withStoredConfig(svc *agentConfigurationService, cfg *models.AgentConfiguration) {
	repo := svc.agentConfigRepo.(*repomocks.AgentConfigurationRepositoryMock)
	repo.GetByUUIDFunc = func(_ context.Context, configUUID uuid.UUID, _ string) (*models.AgentConfiguration, error) {
		if configUUID != cfg.UUID {
			return nil, gorm.ErrRecordNotFound
		}
		return cfg, nil
	}
}

func TestUpdateAgentBindingEnableExpose(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", false)
	svc := h.service()
	withStoredConfig(svc, cfg)

	resp, err := svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{ExposeAsEnv: boolPtr(true)})
	require.NoError(t, err)

	assert.Equal(t, []bool{true}, h.exposeSets)
	assert.Len(t, h.varRows, 4)
	rb := h.callsOf("rb-update")
	require.Len(t, rb, 2)
	assert.Equal(t, "http://gw-runtime:22893/finance-tracker", rb[0].vars["FINANCE_URL"])
	assert.Len(t, h.callsOf("comp-update"), 1)
	assert.True(t, resp.ExposeAsEnv)
}

func TestUpdateAgentBindingDisableExpose(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)

	resp, err := svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{ExposeAsEnv: boolPtr(false)})
	require.NoError(t, err)

	names := []string{"FINANCE_URL", "FINANCE_CARD_URL"}
	rbRemoves := h.callsOf("rb-remove")
	require.Len(t, rbRemoves, 2)
	assert.ElementsMatch(t, []string{"development", "production"}, []string{rbRemoves[0].env, rbRemoves[1].env})
	assert.ElementsMatch(t, names, rbRemoves[0].keys)
	require.Len(t, h.callsOf("comp-remove"), 1)
	assert.ElementsMatch(t, names, h.callsOf("comp-remove")[0].keys)
	require.Len(t, h.callsOf("wl-remove"), 1)
	assert.Equal(t, []uuid.UUID{cfg.UUID}, h.deletedVar)
	assert.Equal(t, []bool{false}, h.exposeSets)
	assert.False(t, resp.ExposeAsEnv)
}

func TestUpdateAgentBindingRename(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)

	_, err := svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{EnvironmentVariables: []models.EnvironmentVariableConfig{{Key: "url", Name: "FIN_ENDPOINT"}}})
	require.NoError(t, err)

	assert.Equal(t, []map[string]string{{"url": "FIN_ENDPOINT"}}, h.renames)
	rbRemoves := h.callsOf("rb-remove")
	require.Len(t, rbRemoves, 2)
	assert.Equal(t, []string{"FINANCE_URL"}, rbRemoves[0].keys, "only the renamed variable is removed")
	rb := h.callsOf("rb-update")
	require.Len(t, rb, 2)
	assert.Equal(t, "http://gw-runtime:22893/finance-tracker", rb[0].vars["FIN_ENDPOINT"])
	assert.Contains(t, rb[0].vars, "FINANCE_CARD_URL")
}

func TestUpdateAgentBindingRenameRejectsClash(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	h.agentVars = append(h.agentVars, models.AgentEnvConfigVariable{ConfigUUID: uuid.New(), VariableName: "OPENAI_URL"})
	svc := h.service()
	withStoredConfig(svc, cfg)

	_, err := svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{EnvironmentVariables: []models.EnvironmentVariableConfig{{Key: "url", Name: "OPENAI_URL"}}})
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Empty(t, h.calls)
}

func TestUpdateAgentBindingNamesWithoutExposeRejected(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", false)
	svc := h.service()
	withStoredConfig(svc, cfg)

	_, err := svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{EnvironmentVariables: []models.EnvironmentVariableConfig{{Key: "url", Name: "FIN"}}})
	require.ErrorIs(t, err, utils.ErrInvalidInput)
}

func TestUpdateAgentBindingDescriptionOnlyNoOCCalls(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)
	var saved *models.AgentConfiguration
	svc.agentConfigRepo.(*repomocks.AgentConfigurationRepositoryMock).UpdateFunc = func(_ context.Context, _ *gorm.DB, c *models.AgentConfiguration) error {
		saved = c
		return nil
	}

	desc := "Budgets and spending"
	resp, err := svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{Description: &desc})
	require.NoError(t, err)

	assert.Empty(t, h.calls)
	require.NotNil(t, saved)
	assert.Equal(t, desc, saved.Description)
	assert.Nil(t, saved.Target, "saving must not rewrite the associations")
	assert.Nil(t, saved.EnvVariables)
	assert.Equal(t, desc, resp.Description)
}

func TestDeleteAgentBindingExposed(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)

	require.NoError(t, svc.DeleteAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName))
	assert.Len(t, h.callsOf("rb-remove"), 2)
	assert.Len(t, h.callsOf("comp-remove"), 1)
	assert.Len(t, h.callsOf("wl-remove"), 1)
	assert.Equal(t, []uuid.UUID{cfg.UUID}, h.deletedCfg)
}

func TestDeleteAgentBindingDynamicOnlyNoOCCalls(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", false)
	svc := h.service()
	withStoredConfig(svc, cfg)

	require.NoError(t, svc.DeleteAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName))
	assert.Empty(t, h.calls)
	assert.Equal(t, []uuid.UUID{cfg.UUID}, h.deletedCfg)
}

func TestModelConfigUpdateWithAgentRowRefused(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)

	_, err := svc.Update(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentModelConfigRequest{Description: "x"})
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Empty(t, h.calls)
}

func TestModelConfigDeleteWithAgentRowRoutesToBinding(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)

	require.NoError(t, svc.Delete(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName))
	assert.Len(t, h.callsOf("rb-remove"), 2)
	assert.Equal(t, []uuid.UUID{cfg.UUID}, h.deletedCfg)
}

func TestModelConfigGetWithAgentRowNotFound(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", false)
	svc := h.service()
	withStoredConfig(svc, cfg)

	_, err := svc.Get(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName)
	require.ErrorIs(t, err, utils.ErrAgentConfigNotFound)
}

func TestGetAgentBindingRejectsLLMRow(t *testing.T) {
	h := newBindingHarness(t)
	llm := &models.AgentConfiguration{UUID: uuid.New(), AgentID: abCallerName, ProjectName: abCallerProject, TypeID: models.AgentConfigTypeIDLLM}
	svc := h.service()
	withStoredConfig(svc, llm)

	_, err := svc.GetAgentBinding(context.Background(), llm.UUID, abOrg, abCallerProject, abCallerName)
	require.ErrorIs(t, err, utils.ErrAgentConfigNotFound)
}

func TestGetAgentBinding(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)

	resp, err := svc.GetAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName)
	require.NoError(t, err)
	assert.Equal(t, "finance", resp.Name)
	assert.Equal(t, abTargetName, resp.Target.AgentName)
	assert.Len(t, resp.Environments, 2)
	assert.Equal(t, []models.EnvironmentVariableConfig{{Key: "url", Name: "FINANCE_URL"}, {Key: "cardurl", Name: "FINANCE_CARD_URL"}}, resp.EnvironmentVariables)
}

func TestListAgentBindingsPaginates(t *testing.T) {
	h := newBindingHarness(t)
	h.existingBinding("finance", false)
	h.existingBinding("booking", false)
	h.existingBinding("travel", false)

	resp, err := h.service().ListAgentBindings(context.Background(), abOrg, abCallerProject, abCallerName, 2, 1)
	require.NoError(t, err)
	assert.Equal(t, 3, resp.Pagination.Count)
	require.Len(t, resp.Bindings, 2)
	assert.Equal(t, "booking", resp.Bindings[0].Name)
	assert.Equal(t, "travel", resp.Bindings[1].Name)
}

func TestDeleteForAgentDeletionAgentRow(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)

	require.NoError(t, svc.DeleteForAgentDeletion(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName, false))
	assert.Empty(t, h.calls, "the agent is being deleted; its workload goes with it")
	assert.Equal(t, []uuid.UUID{cfg.UUID}, h.deletedCfg)
}

func TestUpdateAgentBindingResentNamesDuringBuildAllowed(t *testing.T) {
	h := newBindingHarness(t)
	cfg := h.existingBinding("finance", true)
	svc := h.service()
	withStoredConfig(svc, cfg)
	svc.ocClient.(*clientmocks.OpenChoreoClientMock).ListBuildsFunc = func(context.Context, string, string, string) ([]*models.BuildResponse, error) {
		return []*models.BuildResponse{{Status: client.WorkflowStatusRunning}}, nil
	}

	desc := "Budgets"
	_, err := svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{
			Description: &desc, ExposeAsEnv: boolPtr(true),
			EnvironmentVariables: []models.EnvironmentVariableConfig{{Key: "url", Name: "FINANCE_URL"}, {Key: "cardurl", Name: "FINANCE_CARD_URL"}},
		})
	require.NoError(t, err, "the console resends unchanged names with every save")
	assert.Empty(t, h.calls)

	_, err = svc.UpdateAgentBinding(context.Background(), cfg.UUID, abOrg, abCallerProject, abCallerName,
		models.UpdateAgentBindingRequest{EnvironmentVariables: []models.EnvironmentVariableConfig{{Key: "url", Name: "FIN"}}})
	require.ErrorIs(t, err, utils.ErrBuildInProgress)
}
