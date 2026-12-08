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
	"fmt"

	"github.com/google/uuid"

	"github.com/wso2/agent-manager/agent-manager-service/clients/openchoreosvc/client"
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

// An agent binding (an agent-type configuration) injects two plain variables when it is exposed
// as environment variables: the target's A2A endpoint and its agent card URL.
const (
	agentBindingURLKey     = "url"
	agentBindingCardURLKey = "cardurl"
)

var agentBindingEnvVarKeyOrder = []string{agentBindingURLKey, agentBindingCardURLKey}

// buildAgentBindingEnvironmentVariables returns the binding's variable templates, <PREFIX>_URL
// and <PREFIX>_CARD_URL by default, with the user's overrides applied.
func (s *agentConfigurationService) buildAgentBindingEnvironmentVariables(name string, overrides []models.EnvironmentVariableConfig) ([]EnvConfigTemplate, error) {
	prefix := envVarPrefix(name)
	knownKeys := map[string]envVarKey{
		agentBindingURLKey:     {autoName: prefix + "_URL"},
		agentBindingCardURLKey: {autoName: prefix + "_CARD_URL"},
	}
	return envVarTemplatesFromKeys(knownKeys, agentBindingEnvVarKeyOrder, overrides, agentBindingEnvVarKeyOrder, nil)
}

// rejectEnvVarNameClashes refuses templates whose names the platform injects itself or another
// of the agent's configurations already injects. agentVars is every variable row of the agent,
// read with LockAndListByAgent inside the write's transaction so concurrent writes serialise;
// excludeConfig is the configuration being written, whose own names are not a clash.
func rejectEnvVarNameClashes(agentVars []models.AgentEnvConfigVariable, excludeConfig uuid.UUID, templates []EnvConfigTemplate) error {
	for _, t := range templates {
		if _, reserved := client.SystemInjectedEnvVars[t.Name]; reserved {
			return fmt.Errorf("%w: environment variable name %q is set by the platform", utils.ErrInvalidInput, t.Name)
		}
		for _, v := range agentVars {
			if v.ConfigUUID != excludeConfig && v.VariableName == t.Name {
				return fmt.Errorf("%w: environment variable name %q belongs to another configuration", utils.ErrInvalidInput, t.Name)
			}
		}
	}
	return nil
}
