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

import { useQueryClient } from "@tanstack/react-query";
import { useAuthHooks } from "@agent-management-platform/auth";
import { useApiMutation, useApiQuery } from "./react-query-notifications";
import {
  createAgentBinding,
  deleteAgentBinding,
  getAgentBinding,
  listAgentBindings,
  updateAgentBinding,
} from "../apis/agent-bindings";
import type {
  AgentBindingListResponse,
  AgentBindingPathParams,
  AgentBindingResponse,
  AgentPathParams,
  CreateAgentBindingPathParams,
  CreateAgentBindingRequest,
  DeleteAgentBindingPathParams,
  ListAgentBindingsPathParams,
  ListAgentBindingsQuery,
  UpdateAgentBindingPathParams,
  UpdateAgentBindingRequest,
} from "@agent-management-platform/types";

const QUERY_KEY = "agent-bindings";

export function useListAgentBindings(
  params: ListAgentBindingsPathParams,
  query?: ListAgentBindingsQuery,
) {
  const { getToken } = useAuthHooks();
  return useApiQuery<AgentBindingListResponse>({
    queryKey: [QUERY_KEY, "list", params, query],
    queryFn: () => listAgentBindings(params, query, getToken),
    enabled: !!params.orgName && !!params.projName && !!params.agentName,
  });
}

export function useGetAgentBinding(params: AgentBindingPathParams) {
  const { getToken } = useAuthHooks();
  return useApiQuery<AgentBindingResponse>({
    queryKey: [QUERY_KEY, params],
    queryFn: () => getAgentBinding(params, getToken),
    enabled:
      !!params.orgName &&
      !!params.projName &&
      !!params.agentName &&
      !!params.configId,
  });
}

/**
 * A binding exposed as environment variables changes the caller's variables, which
 * the deploy cards read from the agent-configurations query.
 */
function useInvalidateAgentBindings() {
  const queryClient = useQueryClient();
  return (params: AgentPathParams) => {
    queryClient.invalidateQueries({ queryKey: [QUERY_KEY] });
    queryClient.invalidateQueries({
      queryKey: [
        "agent-configurations",
        {
          orgName: params.orgName,
          projName: params.projName,
          agentName: params.agentName,
        },
      ],
    });
  };
}

export function useCreateAgentBinding() {
  const { getToken } = useAuthHooks();
  const invalidate = useInvalidateAgentBindings();
  return useApiMutation<
    AgentBindingResponse,
    unknown,
    { params: CreateAgentBindingPathParams; body: CreateAgentBindingRequest }
  >({
    action: { verb: "create", target: "agent connection" },
    mutationFn: ({ params, body }) => createAgentBinding(params, body, getToken),
    onSuccess: (_data, variables) => invalidate(variables.params),
  });
}

export function useUpdateAgentBinding() {
  const { getToken } = useAuthHooks();
  const invalidate = useInvalidateAgentBindings();
  return useApiMutation<
    AgentBindingResponse,
    unknown,
    { params: UpdateAgentBindingPathParams; body: UpdateAgentBindingRequest }
  >({
    action: { verb: "update", target: "agent connection" },
    mutationFn: ({ params, body }) => updateAgentBinding(params, body, getToken),
    onSuccess: (_data, variables) => invalidate(variables.params),
  });
}

export function useDeleteAgentBinding() {
  const { getToken } = useAuthHooks();
  const invalidate = useInvalidateAgentBindings();
  return useApiMutation<void, unknown, DeleteAgentBindingPathParams>({
    action: { verb: "delete", target: "agent connection" },
    mutationFn: (params) => deleteAgentBinding(params, getToken),
    onSuccess: (_data, variables) => invalidate(variables),
  });
}
