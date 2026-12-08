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
	"gorm.io/gorm"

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

// CreateAgentBinding binds the caller agent to a target A2A agent of its organization, in every
// environment of the caller's pipeline. With ExposeAsEnv it also writes the binding's variable
// rows and injects them into a platform caller; an external caller gets the addresses in the
// response instead.
func (s *agentConfigurationService) CreateAgentBinding(
	ctx context.Context, ouID, projectName, agentName string, req models.CreateAgentBindingRequest,
) (*models.AgentBindingResponse, error) {
	caller, err := s.ocClient.GetComponent(ctx, ouID, projectName, agentName)
	if err != nil {
		if errors.Is(err, utils.ErrAgentNotFound) {
			return nil, utils.ErrAgentNotFound
		}
		return nil, fmt.Errorf("failed to validate agent: %w", err)
	}
	policy := placementPolicyFor(caller)
	if err := s.rejectIfBuildInProgress(ctx, ouID, projectName, agentName, caller.KindName); err != nil {
		return nil, err
	}

	target, err := s.bindableTarget(ctx, ouID, projectName, agentName, req.Target)
	if err != nil {
		return nil, err
	}
	envs, firstEnvName, err := s.callerPipelineEnvs(ctx, ouID, projectName)
	if err != nil {
		return nil, err
	}
	for _, env := range envs {
		envUUID, err := uuid.Parse(env.UUID)
		if err != nil {
			return nil, fmt.Errorf("invalid environment id %q: %w", env.Name, err)
		}
		if status, reason := s.checkAgentBindingTargetSecurity(ctx, ouID, target, env.Name, envUUID); status == agentBindingTargetNotOAuth {
			return nil, fmt.Errorf("%w: %s", utils.ErrInvalidInput, reason)
		}
	}
	if err := s.rejectDuplicateAgentBinding(ctx, ouID, projectName, agentName, req.Target); err != nil {
		return nil, err
	}

	var templates []EnvConfigTemplate
	if req.ExposeAsEnv {
		if templates, err = s.buildAgentBindingEnvironmentVariables(req.Name, req.EnvironmentVariables); err != nil {
			return nil, errors.Join(utils.ErrInvalidInput, err)
		}
	}

	config := &models.AgentConfiguration{
		Name:        req.Name,
		Description: req.Description,
		AgentID:     agentName,
		TypeID:      models.AgentConfigTypeIDAgent,
		OUID:        ouID,
		ProjectName: projectName,
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		agentVars, err := s.envVariableRepo.LockAndListByAgent(ctx, tx, ouID, projectName, agentName)
		if err != nil {
			return fmt.Errorf("failed to lock agent variable names: %w", err)
		}
		if err := rejectEnvVarNameClashes(agentVars, uuid.Nil, templates); err != nil {
			return err
		}
		if err := s.agentConfigRepo.Create(ctx, tx, config); err != nil {
			return err
		}
		targetUUID, err := uuid.Parse(target.UUID)
		if err != nil {
			return fmt.Errorf("invalid target agent id %q: %w", target.UUID, err)
		}
		config.Target = &models.AgentConfigTarget{
			ConfigUUID:        config.UUID,
			TargetProjectName: target.ProjectName,
			TargetAgentName:   target.Name,
			TargetAgentUUID:   targetUUID,
			ExposeAsEnv:       req.ExposeAsEnv,
		}
		if err := s.agentConfigRepo.SetAgentTarget(ctx, tx, config.Target); err != nil {
			return fmt.Errorf("failed to record binding target: %w", err)
		}
		config.EnvVariables = agentBindingVarRows(config.UUID, envs, templates)
		return s.envVariableRepo.CreateBatch(ctx, tx, config.EnvVariables)
	}); err != nil {
		if errors.Is(err, utils.ErrAgentConfigAlreadyExists) {
			return nil, utils.ErrAgentConfigAlreadyExists
		}
		return nil, fmt.Errorf("failed to create agent binding: %w", err)
	}

	if req.ExposeAsEnv && !policy.external() {
		s.injectAgentBindingEnvVars(ctx, ouID, config, envs, firstEnvName, templates)
	}
	return s.buildAgentBindingResponse(ctx, config, envs, policy)
}

// bindableTarget reads the requested target and refuses one the caller cannot bind: itself, or
// an agent that does not serve A2A. A missing target is ErrTargetAgentNotFound, so the API
// does not report the caller as missing.
func (s *agentConfigurationService) bindableTarget(
	ctx context.Context, ouID, projectName, agentName string, ref models.AgentBindingTarget,
) (*models.AgentResponse, error) {
	if ref.ProjectName == "" || ref.AgentName == "" {
		return nil, fmt.Errorf("%w: target projectName and agentName are required", utils.ErrInvalidInput)
	}
	if ref.ProjectName == projectName && ref.AgentName == agentName {
		return nil, fmt.Errorf("%w: an agent cannot be bound to itself", utils.ErrInvalidInput)
	}
	target, err := getAgent(ctx, s.ocClient, ouID, ref.ProjectName, ref.AgentName)
	if errors.Is(err, utils.ErrAgentNotFound) {
		return nil, fmt.Errorf("%w: %s/%s", utils.ErrTargetAgentNotFound, ref.ProjectName, ref.AgentName)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read target agent: %w", err)
	}
	if !a2aCapable(target) {
		return nil, fmt.Errorf("%w: %s is not an A2A agent", utils.ErrInvalidInput, target.Name)
	}
	return target, nil
}

// rejectDuplicateAgentBinding refuses a second binding of the caller to the same target: it would
// grant nothing new and inject the same addresses twice.
func (s *agentConfigurationService) rejectDuplicateAgentBinding(
	ctx context.Context, ouID, projectName, agentName string, ref models.AgentBindingTarget,
) error {
	bindings, err := s.agentConfigRepo.ListAgentBindingsByAgent(ctx, ouID, projectName, agentName)
	if err != nil {
		return err
	}
	for _, b := range bindings {
		if b.Target != nil && b.Target.TargetProjectName == ref.ProjectName && b.Target.TargetAgentName == ref.AgentName {
			return fmt.Errorf("%w: %s is already bound to %s/%s", utils.ErrAgentConfigAlreadyExists, agentName, ref.ProjectName, ref.AgentName)
		}
	}
	return nil
}

// callerPipelineEnvs returns the environments of the project's deployment pipeline in promotion
// order, and the first of them. A project without a pipeline spans every environment of the
// organization and has no first environment.
func (s *agentConfigurationService) callerPipelineEnvs(ctx context.Context, ouID, projectName string) ([]*models.EnvironmentResponse, string, error) {
	all, err := s.infraResourceManager.ListOrgEnvironments(ctx, ouID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to list environments: %w", err)
	}
	pipeline, err := s.ocClient.GetProjectDeploymentPipeline(ctx, ouID, projectName)
	if errors.Is(err, utils.ErrProjectNotFound) || errors.Is(err, utils.ErrDeploymentPipelineNotFound) || (err == nil && pipeline == nil) {
		return all, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("failed to get deployment pipeline for project %s: %w", projectName, err)
	}
	byName := make(map[string]*models.EnvironmentResponse, len(all))
	for _, env := range all {
		byName[env.Name] = env
	}
	names := client.PipelineEnvironments(pipeline.PromotionPaths)
	envs := make([]*models.EnvironmentResponse, 0, len(names))
	for _, name := range names {
		if env, ok := byName[name]; ok {
			envs = append(envs, env)
		}
	}
	return envs, client.FindFirstEnvironment(pipeline.PromotionPaths), nil
}

func agentBindingVarRows(configUUID uuid.UUID, envs []*models.EnvironmentResponse, templates []EnvConfigTemplate) []models.AgentEnvConfigVariable {
	rows := make([]models.AgentEnvConfigVariable, 0, len(envs)*len(templates))
	for _, env := range envs {
		envUUID, err := uuid.Parse(env.UUID)
		if err != nil {
			continue
		}
		for _, t := range templates {
			rows = append(rows, models.AgentEnvConfigVariable{
				ConfigUUID: configUUID, EnvironmentUUID: envUUID, VariableKey: t.Key, VariableName: t.Name,
			})
		}
	}
	return rows
}

// agentBindingEnvVars renders the binding's variables for one environment.
func agentBindingEnvVars(templates []EnvConfigTemplate, res agentBindingResolution) []client.EnvVar {
	vars := make([]client.EnvVar, 0, len(templates))
	for _, t := range templates {
		value := res.URL
		if t.Key == agentBindingCardURLKey {
			value = res.CardURL
		}
		vars = append(vars, client.EnvVar{Key: t.Name, Value: value})
	}
	return vars
}

// injectAgentBindingEnvVars writes the binding's variables into the caller's ReleaseBinding in
// every environment, and into its Component for the first, as MCP connections do. It is best
// effort: the rows are already committed and deploy and promotion rebuild the variables from
// them, so a failed patch is logged rather than undoing the binding.
func (s *agentConfigurationService) injectAgentBindingEnvVars(
	ctx context.Context, ouID string, config *models.AgentConfiguration, envs []*models.EnvironmentResponse, firstEnvName string,
	templates []EnvConfigTemplate,
) {
	for _, env := range envs {
		envUUID, err := uuid.Parse(env.UUID)
		if err != nil {
			continue
		}
		res, err := s.resolveAgentBindingEnv(ctx, ouID, config, env.Name, envUUID, platformAgentPolicy)
		if err != nil {
			s.logger.Warn("failed to resolve agent binding for env var injection", "environment", env.Name, "error", err)
		}
		vars := agentBindingEnvVars(templates, res)
		if err := s.ocClient.UpdateReleaseBindingEnvVars(ctx, ouID, config.ProjectName, config.AgentID, env.Name, vars); err != nil {
			s.logger.Warn("failed to patch ReleaseBinding with agent binding env vars", "environment", env.Name, "error", err)
		}
		if firstEnvName != "" && env.Name == firstEnvName {
			if err := s.ocClient.UpdateComponentEnvVars(ctx, ouID, config.ProjectName, config.AgentID, vars); err != nil {
				s.logger.Warn("failed to patch Component with agent binding env vars", "environment", env.Name, "error", err)
			}
		}
	}
}

// buildAgentBindingResponse describes the binding in every environment of the caller's pipeline.
func (s *agentConfigurationService) buildAgentBindingResponse(
	ctx context.Context, config *models.AgentConfiguration, envs []*models.EnvironmentResponse, policy placementPolicy,
) (*models.AgentBindingResponse, error) {
	if config.Target == nil {
		return nil, fmt.Errorf("agent binding %s has no target", config.UUID)
	}
	resp := &models.AgentBindingResponse{
		UUID:        config.UUID.String(),
		Name:        config.Name,
		Description: config.Description,
		AgentID:     config.AgentID,
		ProjectName: config.ProjectName,
		Target: models.AgentBindingTargetResponse{
			ProjectName: config.Target.TargetProjectName,
			AgentName:   config.Target.TargetAgentName,
		},
		ExposeAsEnv:          config.Target.ExposeAsEnv,
		EnvironmentVariables: agentBindingVarNames(config.EnvVariables),
		Environments:         make([]models.AgentBindingEnvironment, 0, len(envs)),
		CreatedAt:            config.CreatedAt,
		UpdatedAt:            config.UpdatedAt,
	}
	if target, status, err := s.resolveAgentBindingTarget(ctx, config.OUID, *config.Target); err == nil && status == agentBindingResolved {
		resp.Target.DisplayName = target.DisplayName
	}
	for _, env := range envs {
		envUUID, err := uuid.Parse(env.UUID)
		if err != nil {
			return nil, fmt.Errorf("invalid environment id %q: %w", env.Name, err)
		}
		res, err := s.resolveAgentBindingEnv(ctx, config.OUID, config, env.Name, envUUID, policy)
		if err != nil {
			return nil, err
		}
		resp.Environments = append(resp.Environments, models.AgentBindingEnvironment{
			Name: env.Name, Status: string(res.Status), URL: res.URL, CardURL: res.CardURL, Reason: res.Reason,
		})
	}
	return resp, nil
}

// agentBindingVarNames is the binding's variable name per key, in key order. Every environment
// carries the same names, so the first row of each key is enough.
func agentBindingVarNames(rows []models.AgentEnvConfigVariable) []models.EnvironmentVariableConfig {
	byKey := make(map[string]string, len(agentBindingEnvVarKeyOrder))
	for _, row := range rows {
		if _, seen := byKey[row.VariableKey]; !seen {
			byKey[row.VariableKey] = row.VariableName
		}
	}
	names := make([]models.EnvironmentVariableConfig, 0, len(byKey))
	for _, key := range agentBindingEnvVarKeyOrder {
		if name, ok := byKey[key]; ok {
			names = append(names, models.EnvironmentVariableConfig{Key: key, Name: name})
		}
	}
	return names
}
