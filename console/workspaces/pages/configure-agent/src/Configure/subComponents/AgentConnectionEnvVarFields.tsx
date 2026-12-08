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
  Form,
  FormControlLabel,
  ListingTable,
  Switch,
  Typography,
} from "@wso2/oxygen-ui";
import { TextInput } from "@agent-management-platform/views";
import {
  INPUT_LIMITS,
  type AgentBindingEnvVarKey,
} from "@agent-management-platform/types";
import type { AgentBindingEnvVarNames } from "../../utils/envConfig";
import {
  AGENT_BINDING_ENV_VAR_DESCRIPTIONS,
  AGENT_BINDING_ENV_VAR_KEYS,
  getEnvVarNameError,
} from "../../utils/agentConnection";

const NAME_FIELD_LABELS: Record<AgentBindingEnvVarKey, string> = {
  url: "URL variable name",
  cardurl: "Card URL variable name",
};

interface AgentConnectionEnvVarFieldsProps {
  exposeAsEnv: boolean;
  onExposeAsEnvChange: (exposeAsEnv: boolean) => void;
  names: AgentBindingEnvVarNames;
  onNameChange: (key: AgentBindingEnvVarKey, value: string) => void;
  disabled?: boolean;
}

/** The "Expose as environment variables" switch and the two variable names it reveals. */
export function AgentConnectionEnvVarFields({
  exposeAsEnv,
  onExposeAsEnvChange,
  names,
  onNameChange,
  disabled = false,
}: AgentConnectionEnvVarFieldsProps) {
  return (
    <Form.Section>
      <Form.Subheader>Environment Variables</Form.Subheader>
      <FormControlLabel
        control={
          <Switch
            checked={exposeAsEnv}
            disabled={disabled}
            onChange={(_, checked) => onExposeAsEnvChange(checked)}
          />
        }
        label="Expose as environment variables"
      />
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
        {exposeAsEnv
          ? "The platform injects the connected agent's endpoint and agent card URL into this agent, with each environment's own values. Edit the names only if your code uses different ones."
          : "The connection only grants this agent access to the other agent. Nothing is injected into this agent."}
      </Typography>
      {exposeAsEnv && (
        <ListingTable.Container>
          <ListingTable density="compact">
            <ListingTable.Head>
              <ListingTable.Row>
                <ListingTable.Cell>Variable name</ListingTable.Cell>
                <ListingTable.Cell>Description</ListingTable.Cell>
              </ListingTable.Row>
            </ListingTable.Head>
            <ListingTable.Body>
              {AGENT_BINDING_ENV_VAR_KEYS.map((key) => {
                const error = getEnvVarNameError(names[key]);
                return (
                  <ListingTable.Row key={key}>
                    <ListingTable.Cell>
                      <TextInput
                        slotProps={{
                          htmlInput: { "aria-label": NAME_FIELD_LABELS[key] },
                        }}
                        maxLength={INPUT_LIMITS.KEY}
                        hideCharacterCount
                        value={names[key]}
                        disabled={disabled}
                        onChange={(event) => onNameChange(key, event.target.value)}
                        error={!!error}
                        helperText={error}
                        placeholder="e.g. FINANCE_TRACKER_URL"
                        size="small"
                      />
                    </ListingTable.Cell>
                    <ListingTable.Cell>
                      <Typography variant="body2" color="text.secondary">
                        {AGENT_BINDING_ENV_VAR_DESCRIPTIONS[key]}
                      </Typography>
                    </ListingTable.Cell>
                  </ListingTable.Row>
                );
              })}
            </ListingTable.Body>
          </ListingTable>
        </ListingTable.Container>
      )}
    </Form.Section>
  );
}
