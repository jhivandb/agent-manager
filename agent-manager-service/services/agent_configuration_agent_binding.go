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
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/wso2/agent-manager/agent-manager-service/clients/openchoreosvc/client"
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/repositories"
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

// agentBindingStatus says whether a binding's target can be called in one environment, and if
// not, why.
type agentBindingStatus string

const (
	agentBindingResolved          agentBindingStatus = "resolved"
	agentBindingTargetNotDeployed agentBindingStatus = "targetNotDeployed"
	agentBindingTargetNotOAuth    agentBindingStatus = "targetNotOAuth"
	agentBindingTargetNotProxied  agentBindingStatus = "targetNotProxied"
	agentBindingTargetMissing     agentBindingStatus = "targetMissing"
	agentBindingTargetReplaced    agentBindingStatus = "targetReplaced"
	agentBindingNoGateway         agentBindingStatus = "noGateway"
)

// agentBindingResolution is a binding in one environment: its status, and the addresses the
// caller reaches the target at. The addresses depend only on the environment's gateway and the
// target's name, so they are set for an unresolved target too and empty only without a gateway.
type agentBindingResolution struct {
	Status  agentBindingStatus
	URL     string
	CardURL string
	Reason  string
}

// resolveAgentBindingTarget reads the binding's target. A target that no longer exists, or
// whose name now belongs to a different agent, is reported as a status rather than an error.
func (s *agentConfigurationService) resolveAgentBindingTarget(
	ctx context.Context, ouID string, target models.AgentConfigTarget,
) (*models.AgentResponse, agentBindingStatus, error) {
	agent, err := getAgent(ctx, s.ocClient, ouID, target.TargetProjectName, target.TargetAgentName)
	if errors.Is(err, utils.ErrAgentNotFound) {
		return nil, agentBindingTargetMissing, nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("failed to read target agent %s: %w", target.TargetAgentName, err)
	}
	if agent.UUID != target.TargetAgentUUID.String() {
		return nil, agentBindingTargetReplaced, nil
	}
	return agent, agentBindingResolved, nil
}

// checkAgentBindingTargetSecurity reports whether the target accepts a caller's Agent Identity
// token in the environment: its endpoint must use OAuth with the environment's Thunder (a
// system identity provider) and must not pin audiences, which an Agent Identity token cannot
// carry per target. An external target must also be published through the A2A proxy, the only
// path where its gateway can check the caller. The reason is shown to the user.
func (s *agentConfigurationService) checkAgentBindingTargetSecurity(
	ctx context.Context, ouID string, target *models.AgentResponse, envName string, envUUID uuid.UUID,
) (agentBindingStatus, string) {
	endpoint, err := s.endpointConfigRepo.Get(ctx, ouID, target.ProjectName, target.Name, envName)
	if err != nil {
		if !errors.Is(err, repositories.ErrAgentConfigNotFound) {
			s.logger.Warn("failed to read target endpoint config for agent binding",
				"target", target.Name, "environment", envName, "error", err)
		}
		return agentBindingTargetNotDeployed, fmt.Sprintf("%s is not deployed in %s", target.Name, envName)
	}
	if !endpoint.EnableOAuthSecurity || !hasSystemIdentityProvider(endpoint.OAuthIssuers) {
		return agentBindingTargetNotOAuth,
			fmt.Sprintf("%s must use OAuth security with the environment's identity provider in %s", target.Name, envName)
	}
	if len(endpoint.OAuthAudiences) > 0 {
		return agentBindingTargetNotOAuth,
			fmt.Sprintf("%s pins OAuth audiences in %s; remove them to allow agent bindings", target.Name, envName)
	}
	if isExternalProvisioned(target) {
		if _, err := s.a2aProxyRepo.GetByEnvUUID(ctx, ouID, target.ProjectName, target.Name, envUUID); err != nil {
			if !errors.Is(err, repositories.ErrA2AProxyNotFound) {
				s.logger.Warn("failed to read target A2A proxy for agent binding",
					"target", target.Name, "environment", envName, "error", err)
			}
			return agentBindingTargetNotProxied,
				fmt.Sprintf("%s is an external agent that is not published through the A2A proxy in %s", target.Name, envName)
		}
	}
	return agentBindingResolved, ""
}

func hasSystemIdentityProvider(issuers []string) bool {
	for _, issuer := range issuers {
		if models.IsSystemIdentityProvider(issuer) {
			return true
		}
	}
	return false
}

// resolveAgentBindingEnv resolves a binding in one environment of its caller. A platform caller
// reaches the target's gateway in-cluster (or at its public vhost where the deployment opts into
// that), the rule LLM bindings follow; an external caller runs outside the cluster and gets the
// public vhost.
func (s *agentConfigurationService) resolveAgentBindingEnv(
	ctx context.Context, ouID string, binding *models.AgentConfiguration, envName string, envUUID uuid.UUID, policy placementPolicy,
) (agentBindingResolution, error) {
	if binding.Target == nil {
		return agentBindingResolution{}, fmt.Errorf("agent binding %s has no target", binding.UUID)
	}
	target := *binding.Target

	gateway, err := findIngressGateway(s.gatewayRepo, ouID, envUUID)
	if err != nil {
		return agentBindingResolution{}, err
	}
	if gateway == nil {
		return agentBindingResolution{Status: agentBindingNoGateway, Reason: fmt.Sprintf("no gateway is mapped to %s", envName)}, nil
	}
	url, err := agentBindingURL(gateway, target.TargetAgentName, policy)
	if errors.Is(err, errGatewayRuntimeURLUnregistered) {
		return agentBindingResolution{Status: agentBindingNoGateway, Reason: err.Error()}, nil
	}
	if err != nil {
		return agentBindingResolution{}, err
	}
	res := agentBindingResolution{URL: url, CardURL: url + a2aAgentCardPath}

	agent, status, err := s.resolveAgentBindingTarget(ctx, ouID, target)
	if err != nil {
		return agentBindingResolution{}, err
	}
	if status != agentBindingResolved {
		res.Status = status
		res.Reason = targetStatusReason(status, target)
		return res, nil
	}
	res.Status, res.Reason = s.checkAgentBindingTargetSecurity(ctx, ouID, agent, envName, envUUID)
	return res, nil
}

func agentBindingURL(gateway *models.Gateway, targetName string, policy placementPolicy) (string, error) {
	if policy.external() {
		return agentGatewayURL(gateway, targetName), nil
	}
	contextPath := agentGatewayContext(targetName)
	url, err := buildInternalProxyURL(gateway, &contextPath)
	return strings.TrimRight(url, "/"), err
}

func targetStatusReason(status agentBindingStatus, target models.AgentConfigTarget) string {
	switch status {
	case agentBindingTargetMissing:
		return fmt.Sprintf("agent %s/%s no longer exists", target.TargetProjectName, target.TargetAgentName)
	case agentBindingTargetReplaced:
		return fmt.Sprintf("agent %s/%s was deleted and its name reused by another agent", target.TargetProjectName, target.TargetAgentName)
	}
	return ""
}
