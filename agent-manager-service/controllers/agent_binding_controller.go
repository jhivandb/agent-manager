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

package controllers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/wso2/agent-manager/agent-manager-service/middleware"
	"github.com/wso2/agent-manager/agent-manager-service/middleware/logger"
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/spec"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

// CreateAgentBinding handles POST /orgs/{orgName}/projects/{projName}/agents/{agentName}/agent-configs
func (c *agentConfigurationController) CreateAgentBinding(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	log := logger.GetLogger(ctx)

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var specReq spec.CreateAgentBindingRequest
	if err := json.NewDecoder(r.Body).Decode(&specReq); err != nil {
		utils.WriteErrorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := utils.ValidateConfigName(specReq.Name); err != nil {
		utils.WriteValidationErrorResponse(w, err)
		return
	}

	resp, err := c.agentConfigService.CreateAgentBinding(ctx, middleware.OUIDFromRequest(r),
		r.PathValue(utils.PathParamProjName), r.PathValue(utils.PathParamAgentName), models.CreateAgentBindingRequest{
			Name:                 specReq.Name,
			Description:          getString(specReq.Description),
			Target:               models.AgentBindingTarget{ProjectName: specReq.Target.ProjectName, AgentName: specReq.Target.AgentName},
			ExposeAsEnv:          specReq.ExposeAsEnv != nil && *specReq.ExposeAsEnv,
			EnvironmentVariables: convertEnvVarNames(specReq.EnvironmentVariables),
		})
	if err != nil {
		writeAgentBindingError(w, log, "CreateAgentBinding", err)
		return
	}
	utils.WriteSuccessResponse(w, http.StatusCreated, convertAgentBindingResponse(*resp))
}

// ListAgentBindings handles GET /orgs/{orgName}/projects/{projName}/agents/{agentName}/agent-configs
func (c *agentConfigurationController) ListAgentBindings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	limit := min(max(getIntQueryParam(r, "limit", 20), 1), 100)
	offset := max(getIntQueryParam(r, "offset", 0), 0)

	resp, err := c.agentConfigService.ListAgentBindings(ctx, middleware.OUIDFromRequest(r),
		r.PathValue(utils.PathParamProjName), r.PathValue(utils.PathParamAgentName), limit, offset)
	if err != nil {
		writeAgentBindingError(w, logger.GetLogger(ctx), "ListAgentBindings", err)
		return
	}
	bindings := make([]spec.AgentBindingResponse, 0, len(resp.Bindings))
	for _, b := range resp.Bindings {
		bindings = append(bindings, convertAgentBindingResponse(b))
	}
	utils.WriteSuccessResponse(w, http.StatusOK, spec.AgentBindingListResponse{
		Bindings: bindings,
		Pagination: spec.PaginationInfo{
			Count:  int32(resp.Pagination.Count),  //nolint:gosec // bounded by the binding count of one agent
			Offset: int32(resp.Pagination.Offset), //nolint:gosec // clamped above
			Limit:  int32(resp.Pagination.Limit),  //nolint:gosec // clamped above
		},
	})
}

// GetAgentBinding handles GET /orgs/{orgName}/projects/{projName}/agents/{agentName}/agent-configs/{configId}
func (c *agentConfigurationController) GetAgentBinding(w http.ResponseWriter, r *http.Request) {
	configUUID, ok := agentBindingID(w, r)
	if !ok {
		return
	}
	resp, err := c.agentConfigService.GetAgentBinding(r.Context(), configUUID, middleware.OUIDFromRequest(r),
		r.PathValue(utils.PathParamProjName), r.PathValue(utils.PathParamAgentName))
	if err != nil {
		writeAgentBindingError(w, logger.GetLogger(r.Context()), "GetAgentBinding", err)
		return
	}
	utils.WriteSuccessResponse(w, http.StatusOK, convertAgentBindingResponse(*resp))
}

// UpdateAgentBinding handles PUT /orgs/{orgName}/projects/{projName}/agents/{agentName}/agent-configs/{configId}
func (c *agentConfigurationController) UpdateAgentBinding(w http.ResponseWriter, r *http.Request) {
	configUUID, ok := agentBindingID(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields() // the target cannot change; a request naming one is a mistake, not a no-op
	var specReq spec.UpdateAgentBindingRequest
	if err := decoder.Decode(&specReq); err != nil {
		utils.WriteErrorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	var envVars []models.EnvironmentVariableConfig
	if specReq.EnvironmentVariables != nil {
		envVars = convertEnvVarNames(specReq.EnvironmentVariables)
	}
	resp, err := c.agentConfigService.UpdateAgentBinding(r.Context(), configUUID, middleware.OUIDFromRequest(r),
		r.PathValue(utils.PathParamProjName), r.PathValue(utils.PathParamAgentName), models.UpdateAgentBindingRequest{
			Description:          specReq.Description,
			ExposeAsEnv:          specReq.ExposeAsEnv,
			EnvironmentVariables: envVars,
		})
	if err != nil {
		writeAgentBindingError(w, logger.GetLogger(r.Context()), "UpdateAgentBinding", err)
		return
	}
	utils.WriteSuccessResponse(w, http.StatusOK, convertAgentBindingResponse(*resp))
}

// DeleteAgentBinding handles DELETE /orgs/{orgName}/projects/{projName}/agents/{agentName}/agent-configs/{configId}
func (c *agentConfigurationController) DeleteAgentBinding(w http.ResponseWriter, r *http.Request) {
	configUUID, ok := agentBindingID(w, r)
	if !ok {
		return
	}
	if err := c.agentConfigService.DeleteAgentBinding(r.Context(), configUUID, middleware.OUIDFromRequest(r),
		r.PathValue(utils.PathParamProjName), r.PathValue(utils.PathParamAgentName)); err != nil {
		writeAgentBindingError(w, logger.GetLogger(r.Context()), "DeleteAgentBinding", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func agentBindingID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	configUUID, err := uuid.Parse(r.PathValue(utils.PathParamConfigId))
	if err != nil {
		utils.WriteErrorResponse(w, http.StatusBadRequest, "Invalid agent binding ID")
		return uuid.Nil, false
	}
	return configUUID, true
}

func writeAgentBindingError(w http.ResponseWriter, log *slog.Logger, operation string, err error) {
	switch {
	case errors.Is(err, utils.ErrTargetAgentNotFound):
		utils.WriteErrorResponse(w, http.StatusNotFound, "Target agent not found")
	case errors.Is(err, utils.ErrAgentNotFound):
		utils.WriteErrorResponse(w, http.StatusNotFound, "Agent not found")
	case errors.Is(err, utils.ErrAgentConfigNotFound):
		utils.WriteErrorResponse(w, http.StatusNotFound, "Agent binding not found")
	case errors.Is(err, utils.ErrAgentConfigAlreadyExists):
		utils.WriteErrorResponse(w, http.StatusConflict, "Agent binding already exists")
	case errors.Is(err, utils.ErrBuildInProgress):
		utils.WriteErrorResponse(w, http.StatusConflict, "A build is already in progress for this agent; try again once it finishes")
	case errors.Is(err, utils.ErrInvalidInput):
		utils.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, utils.ErrUnauthorized):
		utils.WriteErrorResponse(w, http.StatusUnauthorized, "Unauthorized access")
	case errors.Is(err, utils.ErrForbidden):
		utils.WriteErrorResponse(w, http.StatusForbidden, "Forbidden")
	default:
		log.Error(operation+": failed", "error", err)
		utils.WriteErrorResponse(w, http.StatusInternalServerError, "Failed to process agent binding")
	}
}

func convertEnvVarNames(vars []spec.EnvironmentVariableConfig) []models.EnvironmentVariableConfig {
	out := make([]models.EnvironmentVariableConfig, 0, len(vars))
	for _, v := range vars {
		out = append(out, models.EnvironmentVariableConfig{Key: v.Key, Name: v.Name})
	}
	return out
}

func convertAgentBindingResponse(b models.AgentBindingResponse) spec.AgentBindingResponse {
	envVars := make([]spec.EnvironmentVariableConfig, 0, len(b.EnvironmentVariables))
	for _, v := range b.EnvironmentVariables {
		envVars = append(envVars, spec.EnvironmentVariableConfig{Key: v.Key, Name: v.Name})
	}
	envs := make([]spec.AgentBindingEnvironment, 0, len(b.Environments))
	for _, e := range b.Environments {
		envs = append(envs, spec.AgentBindingEnvironment{
			Name: e.Name, Status: e.Status, Url: optionalString(e.URL), CardUrl: optionalString(e.CardURL), Reason: optionalString(e.Reason),
		})
	}
	return spec.AgentBindingResponse{
		Uuid:        b.UUID,
		Name:        b.Name,
		Description: optionalString(b.Description),
		AgentId:     b.AgentID,
		ProjectName: b.ProjectName,
		Target: spec.AgentBindingTargetResponse{
			ProjectName: b.Target.ProjectName,
			AgentName:   b.Target.AgentName,
			DisplayName: optionalString(b.Target.DisplayName),
		},
		ExposeAsEnv:          b.ExposeAsEnv,
		EnvironmentVariables: envVars,
		Environments:         envs,
		CreatedAt:            b.CreatedAt,
		UpdatedAt:            b.UpdatedAt,
	}
}
