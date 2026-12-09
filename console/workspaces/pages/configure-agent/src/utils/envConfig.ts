/**
 * Copyright (c) 2026, Choreo Labs LLC. (https://choreolabs.com).
 *
 * Choreo Labs licenses this file to you under the Apache License,
 * Version 2.0 (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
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

import type { EnvVarKey } from "@agent-management-platform/shared-component";
import type { AgentBindingEnvVarKey } from "@agent-management-platform/types";

// The key list itself now lives in shared-component alongside resolveMCPEnvVarSpec,
// which decides which of these keys a given endpoint's security actually needs.
// Re-exported here so the LLM-provider and MCP pages keep their existing imports.
export {
  ENV_VAR_KEYS,
  type EnvVarKey,
} from "@agent-management-platform/shared-component";

// Mirrors envVarPrefix in agent_configuration_service.go, which maps each rune, so
// the "u" flag makes a character outside the BMP one underscore, not two.
function sanitizeEnvVarPrefix(prefix: string): string {
  let sanitized = prefix.replace(/[^A-Za-z0-9_]/gu, "_").toUpperCase();
  if (sanitized.length > 0 && sanitized[0] >= "0" && sanitized[0] <= "9") {
    sanitized = "_" + sanitized;
  }
  return sanitized;
}

export function generateEnvVarNames(prefix: string): Record<EnvVarKey, string> {
  const sanitized = sanitizeEnvVarPrefix(prefix);
  return {
    url: sanitized ? `${sanitized}_URL` : "URL",
    apikey: sanitized ? `${sanitized}_API_KEY` : "API_KEY",
  };
}

// An LLM configuration also gets the provider's template handle (openai, anthropic, ...).
// MCP configurations have no LLM provider, so they keep using ENV_VAR_KEYS alone.
export const LLM_ENV_VAR_KEYS = ["url", "apikey", "provider"] as const;

export type LLMEnvVarKey = (typeof LLM_ENV_VAR_KEYS)[number];

export function generateLLMEnvVarNames(
  prefix: string,
): Record<LLMEnvVarKey, string> {
  const sanitized = sanitizeEnvVarPrefix(prefix);
  return {
    ...generateEnvVarNames(prefix),
    provider: sanitized ? `${sanitized}_PROVIDER` : "PROVIDER",
  };
}

export type AgentBindingEnvVarNames = Record<AgentBindingEnvVarKey, string>;

/** Default names of an agent connection's two variables, as the service derives them. */
export function generateAgentBindingEnvVarNames(
  bindingName: string,
): AgentBindingEnvVarNames {
  const sanitized = sanitizeEnvVarPrefix(bindingName);
  return {
    url: sanitized ? `${sanitized}_URL` : "URL",
    cardurl: sanitized ? `${sanitized}_CARD_URL` : "CARD_URL",
  };
}

export function generateUniqueConfigName(
  identifier: string,
  fallback: string,
  existingNames: string[],
): string {
  const base = (identifier || fallback)
    .replace(/[^A-Za-z0-9-]/g, "-")
    .toLowerCase();
  if (!existingNames.includes(base)) return base;
  let i = 2;
  while (existingNames.includes(`${base}-${i}`)) i++;
  return `${base}-${i}`;
}
