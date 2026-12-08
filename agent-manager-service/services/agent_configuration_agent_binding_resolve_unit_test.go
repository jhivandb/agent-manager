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
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/repositories"
	"github.com/wso2/agent-manager/agent-manager-service/repositories/repomocks"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

const (
	abOrg           = "org"
	abTargetProject = "specialists"
	abTargetName    = "finance-tracker"
	abEnv           = "development"
)

var abTargetUUID = uuid.MustParse("6f1c4f8e-6a39-4c34-9a63-0a1b2c3d4e5f")

func a2aTarget() *models.AgentResponse {
	return &models.AgentResponse{
		UUID:        abTargetUUID.String(),
		Name:        abTargetName,
		DisplayName: "Finance Tracker",
		ProjectName: abTargetProject,
		Provisioning: models.Provisioning{
			Type: string(utils.InternalAgent),
		},
		Type: models.AgentType{SubType: string(utils.AgentSubTypeA2A)},
	}
}

func externalTarget() *models.AgentResponse {
	agent := a2aTarget()
	agent.Provisioning.Type = string(utils.ExternalAgent)
	agent.Type = models.AgentType{}
	return agent
}

func storedTarget() models.AgentConfigTarget {
	return models.AgentConfigTarget{
		TargetProjectName: abTargetProject,
		TargetAgentName:   abTargetName,
		TargetAgentUUID:   abTargetUUID,
	}
}

func oauthEndpoint() *models.AgentConfig {
	return &models.AgentConfig{EnableOAuthSecurity: true, OAuthIssuers: []string{"ThunderKeyManager"}}
}

// resolveService wires the lookups a binding's resolution reads. Nil arguments mean "absent":
// no agent, no endpoint config, no proxy, no gateway.
func resolveService(t *testing.T, target *models.AgentResponse, endpoint *models.AgentConfig, proxied bool, gw *models.Gateway) *agentConfigurationService {
	t.Helper()
	return &agentConfigurationService{
		ocClient: &clientmocks.OpenChoreoClientMock{
			GetComponentFunc: func(_ context.Context, ouID, projectName, name string) (*models.AgentResponse, error) {
				require.Equal(t, abOrg, ouID)
				if target == nil || projectName != target.ProjectName || name != target.Name {
					return nil, utils.ErrAgentNotFound
				}
				return target, nil
			},
		},
		endpointConfigRepo: &repomocks.AgentConfigRepositoryMock{
			GetFunc: func(_ context.Context, ouID, projectName, agentName, envName string) (*models.AgentConfig, error) {
				if endpoint == nil {
					return nil, repositories.ErrAgentConfigNotFound
				}
				return endpoint, nil
			},
		},
		a2aProxyRepo: &repomocks.A2AProxyRepositoryMock{
			GetByEnvUUIDFunc: func(_ context.Context, _, _, _ string, _ uuid.UUID) (*models.A2AProxy, error) {
				if !proxied {
					return nil, repositories.ErrA2AProxyNotFound
				}
				return &models.A2AProxy{}, nil
			},
		},
		gatewayRepo: &repomocks.GatewayRepositoryMock{
			ListWithFiltersFunc: func(repositories.GatewayFilterOptions) ([]*models.Gateway, error) {
				if gw == nil {
					return nil, nil
				}
				return []*models.Gateway{gw}, nil
			},
		},
	}
}

func runtimeGateway() *models.Gateway {
	return &models.Gateway{UUID: uuid.New(), Vhost: "gw.example.com", RuntimeURL: "http://gw-runtime:22893"}
}

func abBindingConfig() *models.AgentConfiguration {
	target := storedTarget()
	return &models.AgentConfiguration{UUID: uuid.New(), Name: "finance", AgentID: "assistant", ProjectName: "personal", Target: &target}
}

func TestResolveAgentBindingTargetMissing(t *testing.T) {
	svc := resolveService(t, nil, nil, false, nil)
	_, status, err := svc.resolveAgentBindingTarget(context.Background(), abOrg, storedTarget())
	require.NoError(t, err)
	assert.Equal(t, agentBindingTargetMissing, status)
}

func TestResolveAgentBindingTargetReplaced(t *testing.T) {
	replaced := a2aTarget()
	replaced.UUID = uuid.NewString()
	svc := resolveService(t, replaced, nil, false, nil)
	_, status, err := svc.resolveAgentBindingTarget(context.Background(), abOrg, storedTarget())
	require.NoError(t, err)
	assert.Equal(t, agentBindingTargetReplaced, status)
}

func TestResolveAgentBindingTargetResolved(t *testing.T) {
	svc := resolveService(t, a2aTarget(), nil, false, nil)
	agent, status, err := svc.resolveAgentBindingTarget(context.Background(), abOrg, storedTarget())
	require.NoError(t, err)
	assert.Equal(t, agentBindingResolved, status)
	assert.Equal(t, abTargetName, agent.Name)
}

func TestCheckSecurityAPIKeyTarget(t *testing.T) {
	svc := resolveService(t, a2aTarget(), &models.AgentConfig{EnableApiKeySecurity: true}, false, nil)
	status, reason := svc.checkAgentBindingTargetSecurity(context.Background(), abOrg, a2aTarget(), abEnv, uuid.New())
	assert.Equal(t, agentBindingTargetNotOAuth, status)
	assert.Equal(t, "finance-tracker must use OAuth security with the environment's identity provider in development", reason)
}

func TestCheckSecurityCustomIssuerOnly(t *testing.T) {
	endpoint := &models.AgentConfig{EnableOAuthSecurity: true, OAuthIssuers: []string{"corporate-okta"}}
	svc := resolveService(t, a2aTarget(), endpoint, false, nil)
	status, _ := svc.checkAgentBindingTargetSecurity(context.Background(), abOrg, a2aTarget(), abEnv, uuid.New())
	assert.Equal(t, agentBindingTargetNotOAuth, status)
}

func TestCheckSecurityEnvThunderIssuer(t *testing.T) {
	endpoint := &models.AgentConfig{EnableOAuthSecurity: true, OAuthIssuers: []string{"corporate-okta", "amp-thunder-acme-development"}}
	svc := resolveService(t, a2aTarget(), endpoint, false, nil)
	status, reason := svc.checkAgentBindingTargetSecurity(context.Background(), abOrg, a2aTarget(), abEnv, uuid.New())
	assert.Equal(t, agentBindingResolved, status)
	assert.Empty(t, reason)
}

func TestCheckSecurityPinnedAudience(t *testing.T) {
	endpoint := oauthEndpoint()
	endpoint.OAuthAudiences = []string{"finance-api"}
	svc := resolveService(t, a2aTarget(), endpoint, false, nil)
	status, reason := svc.checkAgentBindingTargetSecurity(context.Background(), abOrg, a2aTarget(), abEnv, uuid.New())
	assert.Equal(t, agentBindingTargetNotOAuth, status)
	assert.Equal(t, "finance-tracker pins OAuth audiences in development; remove them to allow agent bindings", reason)
}

func TestCheckSecurityNoEndpointConfig(t *testing.T) {
	svc := resolveService(t, a2aTarget(), nil, false, nil)
	status, _ := svc.checkAgentBindingTargetSecurity(context.Background(), abOrg, a2aTarget(), abEnv, uuid.New())
	assert.Equal(t, agentBindingTargetNotDeployed, status)
}

func TestCheckSecurityExternalNotProxied(t *testing.T) {
	svc := resolveService(t, externalTarget(), oauthEndpoint(), false, nil)
	status, reason := svc.checkAgentBindingTargetSecurity(context.Background(), abOrg, externalTarget(), abEnv, uuid.New())
	assert.Equal(t, agentBindingTargetNotProxied, status)
	assert.Equal(t, "finance-tracker is an external agent that is not published through the A2A proxy in development", reason)
}

func TestCheckSecurityExternalProxied(t *testing.T) {
	svc := resolveService(t, externalTarget(), oauthEndpoint(), true, nil)
	status, _ := svc.checkAgentBindingTargetSecurity(context.Background(), abOrg, externalTarget(), abEnv, uuid.New())
	assert.Equal(t, agentBindingResolved, status)
}

func TestResolveEnvPlatformCallerUsesRuntimeURL(t *testing.T) {
	svc := resolveService(t, a2aTarget(), oauthEndpoint(), false, runtimeGateway())
	res, err := svc.resolveAgentBindingEnv(context.Background(), abOrg, abBindingConfig(), abEnv, uuid.New(), platformAgentPolicy)
	require.NoError(t, err)
	assert.Equal(t, agentBindingResolved, res.Status)
	assert.Equal(t, "http://gw-runtime:22893/finance-tracker", res.URL)
	assert.Equal(t, "http://gw-runtime:22893/finance-tracker/.well-known/agent-card.json", res.CardURL)
}

func TestResolveEnvPlatformCallerVhostFallback(t *testing.T) {
	enableGatewayPublicVhostFallback(t)
	gw := runtimeGateway()
	gw.RuntimeURL = ""
	svc := resolveService(t, a2aTarget(), oauthEndpoint(), false, gw)
	res, err := svc.resolveAgentBindingEnv(context.Background(), abOrg, abBindingConfig(), abEnv, uuid.New(), platformAgentPolicy)
	require.NoError(t, err)
	assert.Equal(t, "https://gw.example.com/finance-tracker", res.URL)
}

func TestResolveEnvPlatformCallerNoRuntimeURLNoFallback(t *testing.T) {
	gw := runtimeGateway()
	gw.RuntimeURL = ""
	svc := resolveService(t, a2aTarget(), oauthEndpoint(), false, gw)
	res, err := svc.resolveAgentBindingEnv(context.Background(), abOrg, abBindingConfig(), abEnv, uuid.New(), platformAgentPolicy)
	require.NoError(t, err)
	assert.Equal(t, agentBindingNoGateway, res.Status)
	assert.Empty(t, res.URL)
	assert.Contains(t, res.Reason, "runtimeUrl")
}

func TestResolveEnvExternalCallerUsesPublicVhost(t *testing.T) {
	svc := resolveService(t, a2aTarget(), oauthEndpoint(), false, runtimeGateway())
	res, err := svc.resolveAgentBindingEnv(context.Background(), abOrg, abBindingConfig(), abEnv, uuid.New(), externalAgentPolicy)
	require.NoError(t, err)
	assert.Equal(t, "https://gw.example.com/finance-tracker", res.URL)
	assert.Equal(t, "https://gw.example.com/finance-tracker/.well-known/agent-card.json", res.CardURL)
}

func TestResolveEnvNoGateway(t *testing.T) {
	svc := resolveService(t, a2aTarget(), oauthEndpoint(), false, nil)
	res, err := svc.resolveAgentBindingEnv(context.Background(), abOrg, abBindingConfig(), abEnv, uuid.New(), platformAgentPolicy)
	require.NoError(t, err)
	assert.Equal(t, agentBindingNoGateway, res.Status)
	assert.Empty(t, res.URL)
	assert.Empty(t, res.CardURL)
}

func TestResolveEnvUnresolvedTargetKeepsDeterministicURL(t *testing.T) {
	svc := resolveService(t, a2aTarget(), nil, false, runtimeGateway())
	res, err := svc.resolveAgentBindingEnv(context.Background(), abOrg, abBindingConfig(), abEnv, uuid.New(), platformAgentPolicy)
	require.NoError(t, err)
	assert.Equal(t, agentBindingTargetNotDeployed, res.Status)
	assert.Equal(t, "http://gw-runtime:22893/finance-tracker", res.URL, "the URL depends only on the gateway and the target's name")
}

func TestResolveEnvReplacedTarget(t *testing.T) {
	replaced := a2aTarget()
	replaced.UUID = uuid.NewString()
	svc := resolveService(t, replaced, oauthEndpoint(), false, runtimeGateway())
	res, err := svc.resolveAgentBindingEnv(context.Background(), abOrg, abBindingConfig(), abEnv, uuid.New(), platformAgentPolicy)
	require.NoError(t, err)
	assert.Equal(t, agentBindingTargetReplaced, res.Status)
}
