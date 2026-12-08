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

import {
  encodeRequired,
  httpDELETE,
  httpGET,
  httpPOST,
  httpPUT,
  SERVICE_BASE,
} from "../utils";
import type {
  AgentBindingListResponse,
  AgentBindingResponse,
  CreateAgentBindingPathParams,
  CreateAgentBindingRequest,
  DeleteAgentBindingPathParams,
  GetAgentBindingPathParams,
  ListAgentBindingsPathParams,
  ListAgentBindingsQuery,
  UpdateAgentBindingPathParams,
  UpdateAgentBindingRequest,
} from "@agent-management-platform/types";

function buildBaseUrl(params: {
  orgName?: string;
  projName?: string;
  agentName?: string;
}): string {
  const org = encodeRequired(params.orgName, "orgName");
  const proj = encodeRequired(params.projName, "projName");
  const agent = encodeRequired(params.agentName, "agentName");
  return `${SERVICE_BASE}/orgs/${org}/projects/${proj}/agents/${agent}/agent-configs`;
}

function buildBindingUrl(params: {
  orgName?: string;
  projName?: string;
  agentName?: string;
  configId?: string;
}): string {
  const configId = encodeRequired(params.configId, "configId");
  return `${buildBaseUrl(params)}/${configId}`;
}

export async function listAgentBindings(
  params: ListAgentBindingsPathParams,
  query?: ListAgentBindingsQuery,
  getToken?: () => Promise<string>,
): Promise<AgentBindingListResponse> {
  const token = getToken ? await getToken() : undefined;

  const searchParams: Record<string, string> = {};
  if (query?.limit !== undefined) {
    searchParams.limit = String(query.limit);
  }
  if (query?.offset !== undefined) {
    searchParams.offset = String(query.offset);
  }

  const res = await httpGET(buildBaseUrl(params), { token, searchParams });
  if (!res.ok) throw await res.json();
  return res.json();
}

export async function createAgentBinding(
  params: CreateAgentBindingPathParams,
  body: CreateAgentBindingRequest,
  getToken?: () => Promise<string>,
): Promise<AgentBindingResponse> {
  const token = getToken ? await getToken() : undefined;
  const res = await httpPOST(buildBaseUrl(params), body, { token });
  if (!res.ok) throw await res.json();
  return res.json();
}

export async function getAgentBinding(
  params: GetAgentBindingPathParams,
  getToken?: () => Promise<string>,
): Promise<AgentBindingResponse> {
  const token = getToken ? await getToken() : undefined;
  const res = await httpGET(buildBindingUrl(params), { token });
  if (!res.ok) throw await res.json();
  return res.json();
}

export async function updateAgentBinding(
  params: UpdateAgentBindingPathParams,
  body: UpdateAgentBindingRequest,
  getToken?: () => Promise<string>,
): Promise<AgentBindingResponse> {
  const token = getToken ? await getToken() : undefined;
  const res = await httpPUT(buildBindingUrl(params), body, { token });
  if (!res.ok) throw await res.json();
  return res.json();
}

export async function deleteAgentBinding(
  params: DeleteAgentBindingPathParams,
  getToken?: () => Promise<string>,
): Promise<void> {
  const token = getToken ? await getToken() : undefined;
  const res = await httpDELETE(buildBindingUrl(params), { token });
  if (!res.ok) throw await res.json();
}
