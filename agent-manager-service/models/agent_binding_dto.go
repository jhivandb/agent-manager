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

package models

import "time"

// AgentBindingTarget names the agent a binding may call: any agent of the caller's
// organization, in any project.
type AgentBindingTarget struct {
	ProjectName string `json:"projectName"`
	AgentName   string `json:"agentName"`
}

// CreateAgentBindingRequest binds a caller agent to a target A2A agent.
type CreateAgentBindingRequest struct {
	Name        string             `json:"name"`
	Description string             `json:"description,omitempty"`
	Target      AgentBindingTarget `json:"target"`
	// ExposeAsEnv injects the target's endpoint and card URL into the caller as environment
	// variables. Off, the binding only grants access and makes the target searchable.
	ExposeAsEnv          bool                        `json:"exposeAsEnv"`
	EnvironmentVariables []EnvironmentVariableConfig `json:"environmentVariables,omitempty"`
}

// UpdateAgentBindingRequest changes a binding. Nil fields are left as they are; the target
// cannot change, as a different target is a different grant.
type UpdateAgentBindingRequest struct {
	Description          *string                     `json:"description,omitempty"`
	ExposeAsEnv          *bool                       `json:"exposeAsEnv,omitempty"`
	EnvironmentVariables []EnvironmentVariableConfig `json:"environmentVariables,omitempty"`
}

// AgentBindingTargetResponse is the binding's target as the caller sees it.
type AgentBindingTargetResponse struct {
	ProjectName string `json:"projectName"`
	AgentName   string `json:"agentName"`
	DisplayName string `json:"displayName,omitempty"`
}

// AgentBindingEnvironment is a binding in one environment of the caller's pipeline: whether
// the target can be called there (Status, with Reason when it cannot) and its addresses.
type AgentBindingEnvironment struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	URL     string `json:"url,omitempty"`
	CardURL string `json:"cardUrl,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// AgentBindingResponse is one binding of a caller agent.
type AgentBindingResponse struct {
	UUID                 string                      `json:"uuid"`
	Name                 string                      `json:"name"`
	Description          string                      `json:"description,omitempty"`
	AgentID              string                      `json:"agentId"`
	ProjectName          string                      `json:"projectName"`
	Target               AgentBindingTargetResponse  `json:"target"`
	ExposeAsEnv          bool                        `json:"exposeAsEnv"`
	EnvironmentVariables []EnvironmentVariableConfig `json:"environmentVariables"`
	Environments         []AgentBindingEnvironment   `json:"environments"`
	CreatedAt            time.Time                   `json:"createdAt"`
	UpdatedAt            time.Time                   `json:"updatedAt"`
}

// AgentBindingListResponse is a page of a caller's bindings.
type AgentBindingListResponse struct {
	Bindings   []AgentBindingResponse `json:"bindings"`
	Pagination PaginationInfo         `json:"pagination"`
}
