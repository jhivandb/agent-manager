/**
 * Copyright (c) 2026, Choreo Labs LLC. (https://choreolabs.com).
 *
 * Choreo Labs licenses this file to you under the Apache License,
 * Version 2.0 (the "License"); you may not use this file except
 * in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

import type { AgentPathParams, ListQuery } from "./common";
import type { PaginationInfo } from "./agent-model-configs";

// An agent binding (an "agent connection" in the console) lets the caller agent
// reach another A2A agent of the same org. Served under .../agents/{agent}/agent-configs.

/** The two variables a binding can inject into the caller. */
export type AgentBindingEnvVarKey = "url" | "cardurl";

export interface AgentBindingEnvVar {
  key: AgentBindingEnvVarKey;
  name: string;
}

export interface AgentBindingTarget {
  projectName: string;
  agentName: string;
}

export interface AgentBindingTargetResponse extends AgentBindingTarget {
  displayName?: string;
}

export type AgentBindingEnvironmentStatus =
  | "resolved"
  | "targetNotDeployed"
  | "targetNotOAuth"
  | "targetNotProxied"
  | "targetMissing"
  | "targetReplaced"
  | "noGateway";

export interface AgentBindingEnvironment {
  name: string;
  status: AgentBindingEnvironmentStatus;
  /** The target's A2A endpoint as the caller reaches it. */
  url?: string;
  cardUrl?: string;
  /** Why the target cannot be called, when status is not resolved. */
  reason?: string;
}

export interface AgentBindingResponse {
  uuid: string;
  name: string;
  description?: string;
  /** Name of the caller agent. */
  agentId: string;
  /** Project of the caller agent. */
  projectName: string;
  target: AgentBindingTargetResponse;
  exposeAsEnv: boolean;
  environmentVariables: AgentBindingEnvVar[];
  environments: AgentBindingEnvironment[];
  createdAt: string;
  updatedAt: string;
}

export interface AgentBindingListResponse {
  bindings: AgentBindingResponse[];
  pagination: PaginationInfo;
}

export interface CreateAgentBindingRequest {
  name: string;
  description?: string;
  target: AgentBindingTarget;
  exposeAsEnv?: boolean;
  environmentVariables?: AgentBindingEnvVar[];
}

/** The target is immutable, so an update never names one. */
export interface UpdateAgentBindingRequest {
  description?: string;
  exposeAsEnv?: boolean;
  environmentVariables?: AgentBindingEnvVar[];
}

export type ListAgentBindingsPathParams = AgentPathParams;
export type CreateAgentBindingPathParams = AgentPathParams;

export interface AgentBindingPathParams extends AgentPathParams {
  configId: string | undefined;
}

export type GetAgentBindingPathParams = AgentBindingPathParams;
export type UpdateAgentBindingPathParams = AgentBindingPathParams;
export type DeleteAgentBindingPathParams = AgentBindingPathParams;
export type ListAgentBindingsQuery = ListQuery;
