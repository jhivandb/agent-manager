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

import type {
  AgentBindingEnvironmentStatus,
  AgentBindingEnvVar,
  AgentBindingEnvVarKey,
} from "@agent-management-platform/types";
import type { AgentBindingEnvVarNames } from "./envConfig";

// An agent connection is the console's name for an agent binding.

export const AGENT_BINDING_ENV_VAR_KEYS: AgentBindingEnvVarKey[] = ["url", "cardurl"];

export const AGENT_BINDING_ENV_VAR_DESCRIPTIONS: Record<AgentBindingEnvVarKey, string> = {
  url: "A2A endpoint of the connected agent",
  cardurl: "Agent card URL of the connected agent",
};

// The service's ValidateConfigName and EnvironmentVariableConfig.name rules.
const BINDING_NAME_PATTERN = /^[a-zA-Z0-9 _-]+$/;
const ENV_VAR_NAME_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/;

export function getBindingNameError(name: string): string | undefined {
  const trimmed = name.trim();
  if (!trimmed) return "Enter a name.";
  if (!BINDING_NAME_PATTERN.test(trimmed)) {
    return "Use only letters, digits, spaces, hyphens and underscores.";
  }
  return undefined;
}

export function getEnvVarNameError(name: string): string | undefined {
  const trimmed = name.trim();
  if (!trimmed) return "Enter a variable name.";
  if (!ENV_VAR_NAME_PATTERN.test(trimmed)) {
    return "Start with a letter or underscore; use only letters, digits and underscores.";
  }
  return undefined;
}

export function toEnvVarList(names: AgentBindingEnvVarNames): AgentBindingEnvVar[] {
  return AGENT_BINDING_ENV_VAR_KEYS.map((key) => ({ key, name: names[key].trim() }));
}

export function fromEnvVarList(
  envVars: AgentBindingEnvVar[],
  fallback: AgentBindingEnvVarNames,
): AgentBindingEnvVarNames {
  const names = { ...fallback };
  for (const envVar of envVars) {
    names[envVar.key] = envVar.name;
  }
  return names;
}

const STATUS_LABELS: Record<AgentBindingEnvironmentStatus, string> = {
  resolved: "Reachable",
  targetNotDeployed: "Target not deployed",
  targetNotOAuth: "Target not using OAuth",
  targetNotProxied: "Target not on the gateway",
  targetMissing: "Target missing",
  targetReplaced: "Target replaced",
  noGateway: "No gateway",
};

export function getBindingStatusLabel(status: AgentBindingEnvironmentStatus): string {
  return STATUS_LABELS[status] ?? status;
}
