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
	"log/slog"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/wso2/agent-manager/agent-manager-service/clients/clientmocks"
	"github.com/wso2/agent-manager/agent-manager-service/clients/openchoreosvc/client"
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/repositories"
	"github.com/wso2/agent-manager/agent-manager-service/repositories/repomocks"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

func noopTxDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: &noopTxPool{}}), &gorm.Config{DisableAutomaticPing: true})
	require.NoError(t, err)
	return db
}

// envListStub serves ListOrgEnvironments; every other InfraResourceManager method panics.
type envListStub struct {
	InfraResourceManager
	envs []*models.EnvironmentResponse
}

func (s envListStub) ListOrgEnvironments(context.Context, string) ([]*models.EnvironmentResponse, error) {
	return s.envs, nil
}

var (
	abDevUUID  = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	abProdUUID = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

const (
	abCallerProject = "personal"
	abCallerName    = "assistant"
)

// envVarCall is one env var patch the service sent to OpenChoreo.
type envVarCall struct {
	op   string // "rb-update", "comp-update", "rb-remove", "comp-remove", "wl-remove"
	env  string
	vars map[string]string
	keys []string
}

// bindingHarness is a service with a caller (platform or external) in a dev→prod pipeline and
// the finance-tracker target in another project, recording what it writes.
type bindingHarness struct {
	t          *testing.T
	caller     *models.AgentResponse
	target     *models.AgentResponse
	endpoints  map[string]*models.AgentConfig // target's endpoint config per env name
	gateway    *models.Gateway
	bindings   []models.AgentConfiguration // the caller's existing bindings
	agentVars  []models.AgentEnvConfigVariable
	configRows map[uuid.UUID][]models.AgentEnvConfigVariable // env var rows per config, for reads

	mu         sync.Mutex
	created    []*models.AgentConfiguration
	targets    []*models.AgentConfigTarget
	varRows    []models.AgentEnvConfigVariable
	calls      []envVarCall
	deletedCfg []uuid.UUID
	deletedVar []uuid.UUID
	exposeSets []bool
	renames    []map[string]string
}

func newBindingHarness(t *testing.T) *bindingHarness {
	return &bindingHarness{
		t:          t,
		caller:     &models.AgentResponse{UUID: uuid.NewString(), Name: abCallerName, ProjectName: abCallerProject, Provisioning: models.Provisioning{Type: string(utils.InternalAgent)}},
		target:     a2aTarget(),
		endpoints:  map[string]*models.AgentConfig{"development": oauthEndpoint(), "production": oauthEndpoint()},
		gateway:    runtimeGateway(),
		configRows: map[uuid.UUID][]models.AgentEnvConfigVariable{},
	}
}

func (h *bindingHarness) record(c envVarCall) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, c)
}

func envVarMap(vars []client.EnvVar) map[string]string {
	m := make(map[string]string, len(vars))
	for _, v := range vars {
		m[v.Key] = v.Value
	}
	return m
}

func (h *bindingHarness) callsOf(op string) []envVarCall {
	var out []envVarCall
	for _, c := range h.calls {
		if c.op == op {
			out = append(out, c)
		}
	}
	return out
}

func (h *bindingHarness) service() *agentConfigurationService {
	t := h.t
	envs := []*models.EnvironmentResponse{
		{UUID: abDevUUID.String(), Name: "development"},
		{UUID: abProdUUID.String(), Name: "production"},
	}
	return &agentConfigurationService{
		db:                   noopTxDB(t),
		logger:               slog.Default(),
		infraResourceManager: envListStub{envs: envs},
		ocClient: &clientmocks.OpenChoreoClientMock{
			GetComponentFunc: func(_ context.Context, _, projectName, name string) (*models.AgentResponse, error) {
				for _, a := range []*models.AgentResponse{h.caller, h.target} {
					if a != nil && a.ProjectName == projectName && a.Name == name {
						return a, nil
					}
				}
				return nil, utils.ErrAgentNotFound
			},
			ListBuildsFunc: func(context.Context, string, string, string) ([]*models.BuildResponse, error) {
				return nil, nil
			},
			GetProjectDeploymentPipelineFunc: func(_ context.Context, _, projectName string) (*models.DeploymentPipelineResponse, error) {
				require.Equal(t, abCallerProject, projectName, "only the caller's pipeline matters")
				return &models.DeploymentPipelineResponse{PromotionPaths: []models.PromotionPath{{
					SourceEnvironmentRef:  "development",
					TargetEnvironmentRefs: []models.TargetEnvironmentRef{{Name: "production"}},
				}}}, nil
			},
			UpdateReleaseBindingEnvVarsFunc: func(_ context.Context, _, _, _, envName string, vars []client.EnvVar) error {
				h.record(envVarCall{op: "rb-update", env: envName, vars: envVarMap(vars)})
				return nil
			},
			UpdateComponentEnvVarsFunc: func(_ context.Context, _, _, _ string, vars []client.EnvVar) error {
				h.record(envVarCall{op: "comp-update", vars: envVarMap(vars)})
				return nil
			},
			RemoveReleaseBindingEnvVarsFunc: func(_ context.Context, _, _, _, envName string, keys []string) error {
				h.record(envVarCall{op: "rb-remove", env: envName, keys: keys})
				return nil
			},
			RemoveComponentEnvironmentVariablesFunc: func(_ context.Context, _, _, _ string, keys []string) error {
				h.record(envVarCall{op: "comp-remove", keys: keys})
				return nil
			},
			RemoveWorkloadEnvVarsFunc: func(_ context.Context, _, _ string, keys []string) error {
				h.record(envVarCall{op: "wl-remove", keys: keys})
				return nil
			},
		},
		agentConfigRepo: &repomocks.AgentConfigurationRepositoryMock{
			CreateFunc: func(_ context.Context, _ *gorm.DB, config *models.AgentConfiguration) error {
				if config.UUID == uuid.Nil {
					config.UUID = uuid.New()
				}
				h.created = append(h.created, config)
				return nil
			},
			SetAgentTargetFunc: func(_ context.Context, _ *gorm.DB, target *models.AgentConfigTarget) error {
				h.targets = append(h.targets, target)
				return nil
			},
			SetAgentTargetExposeAsEnvFunc: func(_ context.Context, _ *gorm.DB, _ uuid.UUID, expose bool) error {
				h.exposeSets = append(h.exposeSets, expose)
				return nil
			},
			ListAgentBindingsByAgentFunc: func(context.Context, string, string, string) ([]models.AgentConfiguration, error) {
				return h.bindings, nil
			},
			DeleteFunc: func(_ context.Context, _ *gorm.DB, configUUID uuid.UUID, _ string) error {
				h.deletedCfg = append(h.deletedCfg, configUUID)
				return nil
			},
			UpdateFunc: func(context.Context, *gorm.DB, *models.AgentConfiguration) error { return nil },
		},
		envVariableRepo: &repomocks.AgentEnvConfigVariableRepositoryMock{
			LockAndListByAgentFunc: func(context.Context, *gorm.DB, string, string, string) ([]models.AgentEnvConfigVariable, error) {
				return h.agentVars, nil
			},
			CreateBatchFunc: func(_ context.Context, _ *gorm.DB, rows []models.AgentEnvConfigVariable) error {
				h.varRows = append(h.varRows, rows...)
				return nil
			},
			ListByConfigFunc: func(_ context.Context, configUUID uuid.UUID) ([]models.AgentEnvConfigVariable, error) {
				return h.configRows[configUUID], nil
			},
			DeleteByConfigFunc: func(_ context.Context, _ *gorm.DB, configUUID uuid.UUID) error {
				h.deletedVar = append(h.deletedVar, configUUID)
				return nil
			},
			UpdateVariableNamesFunc: func(_ context.Context, _ *gorm.DB, _ uuid.UUID, names map[string]string) error {
				h.renames = append(h.renames, names)
				return nil
			},
		},
		endpointConfigRepo: &repomocks.AgentConfigRepositoryMock{
			GetFunc: func(_ context.Context, _, _, _, envName string) (*models.AgentConfig, error) {
				if e, ok := h.endpoints[envName]; ok && e != nil {
					return e, nil
				}
				return nil, repositories.ErrAgentConfigNotFound
			},
		},
		a2aProxyRepo: &repomocks.A2AProxyRepositoryMock{
			GetByEnvUUIDFunc: func(context.Context, string, string, string, uuid.UUID) (*models.A2AProxy, error) {
				return nil, repositories.ErrA2AProxyNotFound
			},
		},
		gatewayRepo: &repomocks.GatewayRepositoryMock{
			ListWithFiltersFunc: func(repositories.GatewayFilterOptions) ([]*models.Gateway, error) {
				if h.gateway == nil {
					return nil, nil
				}
				return []*models.Gateway{h.gateway}, nil
			},
		},
	}
}

// existingBinding seeds a binding of the caller to the target, exposed or not, with variable
// rows in both environments when exposed.
func (h *bindingHarness) existingBinding(name string, expose bool) *models.AgentConfiguration {
	target := storedTarget()
	target.ExposeAsEnv = expose
	cfg := models.AgentConfiguration{
		UUID: uuid.New(), Name: name, AgentID: abCallerName, ProjectName: abCallerProject,
		OUID: abOrg, TypeID: models.AgentConfigTypeIDAgent, Target: &target,
	}
	if expose {
		prefix := envVarPrefix(name)
		for _, env := range []uuid.UUID{abDevUUID, abProdUUID} {
			cfg.EnvVariables = append(cfg.EnvVariables,
				models.AgentEnvConfigVariable{ConfigUUID: cfg.UUID, EnvironmentUUID: env, VariableKey: "url", VariableName: prefix + "_URL"},
				models.AgentEnvConfigVariable{ConfigUUID: cfg.UUID, EnvironmentUUID: env, VariableKey: "cardurl", VariableName: prefix + "_CARD_URL"},
			)
		}
		h.configRows[cfg.UUID] = cfg.EnvVariables
		h.agentVars = append(h.agentVars, cfg.EnvVariables...)
	}
	h.bindings = append(h.bindings, cfg)
	return &h.bindings[len(h.bindings)-1]
}
