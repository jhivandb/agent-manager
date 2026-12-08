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
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

func templateNames(templates []EnvConfigTemplate) map[string]string {
	names := make(map[string]string, len(templates))
	for _, t := range templates {
		names[t.Key] = t.Name
	}
	return names
}

func TestAgentBindingEnvVarsDefaults(t *testing.T) {
	svc := &agentConfigurationService{}
	templates, err := svc.buildAgentBindingEnvironmentVariables("finance-tracker", nil)
	require.NoError(t, err)
	require.Len(t, templates, 2)
	assert.Equal(t, map[string]string{"url": "FINANCE_TRACKER_URL", "cardurl": "FINANCE_TRACKER_CARD_URL"}, templateNames(templates))
	for _, tmpl := range templates {
		assert.False(t, tmpl.IsSecret, tmpl.Key)
	}
}

func TestAgentBindingEnvVarsOverride(t *testing.T) {
	svc := &agentConfigurationService{}
	templates, err := svc.buildAgentBindingEnvironmentVariables("finance-tracker",
		[]models.EnvironmentVariableConfig{{Key: "url", Name: "FIN_URL"}})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"url": "FIN_URL", "cardurl": "FINANCE_TRACKER_CARD_URL"}, templateNames(templates))
}

func TestAgentBindingEnvVarsRejectsUnknownKey(t *testing.T) {
	svc := &agentConfigurationService{}
	_, err := svc.buildAgentBindingEnvironmentVariables("finance-tracker",
		[]models.EnvironmentVariableConfig{{Key: "apikey", Name: "FIN_KEY"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "url, cardurl")
}

func TestAgentBindingEnvVarsRejectsDuplicateNames(t *testing.T) {
	svc := &agentConfigurationService{}
	_, err := svc.buildAgentBindingEnvironmentVariables("finance-tracker", []models.EnvironmentVariableConfig{
		{Key: "url", Name: "FIN"},
		{Key: "cardurl", Name: "FIN"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate environment variable name")
}

func TestLLMEnvVarsUnknownKeyMessageUnchanged(t *testing.T) {
	svc := &agentConfigurationService{}
	_, err := svc.buildEnvironmentVariables("openai", []models.EnvironmentVariableConfig{{Key: "cardurl", Name: "X"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must be one of url, apikey, provider")
}

func clashAgentVars(llmConfig, bindingConfig uuid.UUID) []models.AgentEnvConfigVariable {
	return []models.AgentEnvConfigVariable{
		{ConfigUUID: llmConfig, VariableKey: "url", VariableName: "OPENAI_URL"},
		{ConfigUUID: llmConfig, VariableKey: "apikey", VariableName: "OPENAI_API_KEY"},
		{ConfigUUID: bindingConfig, VariableKey: "url", VariableName: "FIN_URL"},
	}
}

func TestRejectEnvVarNameClashesSystemInjected(t *testing.T) {
	err := rejectEnvVarNameClashes(nil, uuid.Nil, []EnvConfigTemplate{{Key: "url", Name: "AMP_AGENTID_CLIENT_ID"}})
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Contains(t, err.Error(), "AMP_AGENTID_CLIENT_ID")
}

func TestRejectEnvVarNameClashesOtherConfig(t *testing.T) {
	llmConfig, bindingConfig := uuid.New(), uuid.New()
	agentVars := clashAgentVars(llmConfig, bindingConfig)

	err := rejectEnvVarNameClashes(agentVars, uuid.Nil, []EnvConfigTemplate{{Key: "url", Name: "OPENAI_URL"}})
	require.ErrorIs(t, err, utils.ErrInvalidInput)
	assert.Contains(t, err.Error(), "OPENAI_URL")

	require.NoError(t, rejectEnvVarNameClashes(agentVars, bindingConfig, []EnvConfigTemplate{{Key: "url", Name: "FIN_URL"}}),
		"a binding keeps its own names on a rename")
}
