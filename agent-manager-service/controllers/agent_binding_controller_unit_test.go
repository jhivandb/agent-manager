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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wso2/agent-manager/agent-manager-service/middleware"
	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/services"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

// bindingServiceStub serves the agent binding methods; any other AgentConfigurationService call
// panics on the nil embed.
type bindingServiceStub struct {
	services.AgentConfigurationService
	createErr  error
	gotCreate  models.CreateAgentBindingRequest
	gotUpdate  models.UpdateAgentBindingRequest
	getErr     error
	deleteErr  error
	list       []models.AgentBindingResponse
	gotLimit   int
	gotOffset  int
	deletedIDs []uuid.UUID
}

func sampleBinding() *models.AgentBindingResponse {
	return &models.AgentBindingResponse{
		UUID: uuid.NewString(), Name: "finance-tracker", AgentID: "assistant", ProjectName: "personal",
		Target:      models.AgentBindingTargetResponse{ProjectName: "specialists", AgentName: "finance-tracker"},
		ExposeAsEnv: true,
		EnvironmentVariables: []models.EnvironmentVariableConfig{
			{Key: "url", Name: "FINANCE_TRACKER_URL"}, {Key: "cardurl", Name: "FINANCE_TRACKER_CARD_URL"},
		},
		Environments: []models.AgentBindingEnvironment{
			{Name: "development", Status: "resolved", URL: "http://gw/finance-tracker"},
			{Name: "production", Status: "targetNotDeployed", Reason: "finance-tracker is not deployed in production"},
		},
	}
}

func (s *bindingServiceStub) CreateAgentBinding(_ context.Context, _, _, _ string, req models.CreateAgentBindingRequest) (*models.AgentBindingResponse, error) {
	s.gotCreate = req
	if s.createErr != nil {
		return nil, s.createErr
	}
	return sampleBinding(), nil
}

func (s *bindingServiceStub) GetAgentBinding(context.Context, uuid.UUID, string, string, string) (*models.AgentBindingResponse, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return sampleBinding(), nil
}

func (s *bindingServiceStub) ListAgentBindings(_ context.Context, _, _, _ string, limit, offset int) (*models.AgentBindingListResponse, error) {
	s.gotLimit, s.gotOffset = limit, offset
	return &models.AgentBindingListResponse{Bindings: s.list, Pagination: models.PaginationInfo{Count: len(s.list), Limit: limit, Offset: offset}}, nil
}

func (s *bindingServiceStub) UpdateAgentBinding(_ context.Context, _ uuid.UUID, _, _, _ string, req models.UpdateAgentBindingRequest) (*models.AgentBindingResponse, error) {
	s.gotUpdate = req
	return sampleBinding(), nil
}

func (s *bindingServiceStub) DeleteAgentBinding(_ context.Context, id uuid.UUID, _, _, _ string) error {
	s.deletedIDs = append(s.deletedIDs, id)
	return s.deleteErr
}

func bindingRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, "/orgs/acme/projects/personal/agents/assistant/agent-configs"+path, strings.NewReader(body))
	req.SetPathValue(utils.PathParamProjName, "personal")
	req.SetPathValue(utils.PathParamAgentName, "assistant")
	if id := strings.TrimPrefix(path, "/"); id != "" {
		req.SetPathValue(utils.PathParamConfigId, id)
	}
	return req.WithContext(middleware.WithResolvedOrg(req.Context(), middleware.ResolvedOrg{OUID: "ou-acme"}))
}

func serve(t *testing.T, stub *bindingServiceStub, handler func(AgentConfigurationController) http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler(NewAgentConfigurationController(stub))(rec, req)
	return rec
}

func createHandler(c AgentConfigurationController) http.HandlerFunc { return c.CreateAgentBinding }
func getHandler(c AgentConfigurationController) http.HandlerFunc    { return c.GetAgentBinding }
func listHandler(c AgentConfigurationController) http.HandlerFunc   { return c.ListAgentBindings }
func updateHandler(c AgentConfigurationController) http.HandlerFunc { return c.UpdateAgentBinding }
func deleteHandler(c AgentConfigurationController) http.HandlerFunc { return c.DeleteAgentBinding }

const createBody = `{"name":"finance-tracker","target":{"projectName":"specialists","agentName":"finance-tracker"},"exposeAsEnv":true,"environmentVariables":[{"key":"url","name":"FIN_URL"}]}`

func TestCreateAgentBinding201(t *testing.T) {
	stub := &bindingServiceStub{}
	rec := serve(t, stub, createHandler, bindingRequest(http.MethodPost, "", createBody))

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, models.CreateAgentBindingRequest{
		Name:                 "finance-tracker",
		Target:               models.AgentBindingTarget{ProjectName: "specialists", AgentName: "finance-tracker"},
		ExposeAsEnv:          true,
		EnvironmentVariables: []models.EnvironmentVariableConfig{{Key: "url", Name: "FIN_URL"}},
	}, stub.gotCreate)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	envs := body["environments"].([]any)
	require.Len(t, envs, 2)
	assert.Equal(t, "targetNotDeployed", envs[1].(map[string]any)["status"])
	assert.NotContains(t, envs[1].(map[string]any), "url", "an empty URL is left out")
}

func TestCreateAgentBindingErrorStatuses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{fmt.Errorf("%w: specialists/gone", utils.ErrTargetAgentNotFound), http.StatusNotFound},
		{utils.ErrAgentNotFound, http.StatusNotFound},
		{utils.ErrAgentConfigAlreadyExists, http.StatusConflict},
		{fmt.Errorf("%w: finance-tracker must use OAuth security", utils.ErrInvalidInput), http.StatusBadRequest},
		{utils.ErrBuildInProgress, http.StatusConflict},
		{fmt.Errorf("boom"), http.StatusInternalServerError},
	} {
		rec := serve(t, &bindingServiceStub{createErr: tc.err}, createHandler, bindingRequest(http.MethodPost, "", createBody))
		assert.Equal(t, tc.code, rec.Code, tc.err.Error())
	}
	rec := serve(t, &bindingServiceStub{createErr: fmt.Errorf("%w: specialists/gone", utils.ErrTargetAgentNotFound)},
		createHandler, bindingRequest(http.MethodPost, "", createBody))
	assert.Contains(t, rec.Body.String(), "Target agent not found")
}

func TestCreateAgentBindingInvalidName400(t *testing.T) {
	rec := serve(t, &bindingServiceStub{}, createHandler,
		bindingRequest(http.MethodPost, "", `{"name":"Bad Name!","target":{"projectName":"p","agentName":"a"}}`))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGetAgentBindingNotFound404(t *testing.T) {
	rec := serve(t, &bindingServiceStub{getErr: utils.ErrAgentConfigNotFound}, getHandler, bindingRequest(http.MethodGet, "/"+uuid.NewString(), ""))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestGetAgentBindingInvalidID400(t *testing.T) {
	rec := serve(t, &bindingServiceStub{}, getHandler, bindingRequest(http.MethodGet, "/not-a-uuid", ""))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestListAgentBindingsClampsPaging(t *testing.T) {
	stub := &bindingServiceStub{list: []models.AgentBindingResponse{*sampleBinding()}}
	req := bindingRequest(http.MethodGet, "", "")
	req.URL.RawQuery = "limit=500&offset=-3"
	rec := serve(t, stub, listHandler, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 100, stub.gotLimit)
	assert.Equal(t, 0, stub.gotOffset)
	assert.Contains(t, rec.Body.String(), `"bindings":[`)
}

func TestUpdateAgentBindingTargetImmutable(t *testing.T) {
	rec := serve(t, &bindingServiceStub{}, updateHandler,
		bindingRequest(http.MethodPut, "/"+uuid.NewString(), `{"target":{"projectName":"p","agentName":"other"}}`))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestUpdateAgentBindingPassesOnlyGivenFields(t *testing.T) {
	stub := &bindingServiceStub{}
	rec := serve(t, stub, updateHandler, bindingRequest(http.MethodPut, "/"+uuid.NewString(), `{"exposeAsEnv":false}`))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, stub.gotUpdate.ExposeAsEnv)
	assert.False(t, *stub.gotUpdate.ExposeAsEnv)
	assert.Nil(t, stub.gotUpdate.Description)
	assert.Nil(t, stub.gotUpdate.EnvironmentVariables)
}

func TestDeleteAgentBinding204(t *testing.T) {
	stub := &bindingServiceStub{}
	id := uuid.New()
	rec := serve(t, stub, deleteHandler, bindingRequest(http.MethodDelete, "/"+id.String(), ""))
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, []uuid.UUID{id}, stub.deletedIDs)
}
