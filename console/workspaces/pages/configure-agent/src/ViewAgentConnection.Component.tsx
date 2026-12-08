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

import { useMemo, useState } from "react";
import { generatePath, useParams } from "react-router-dom";
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Grid,
  ListingTable,
  Stack,
  Tooltip,
  Typography,
} from "@wso2/oxygen-ui";
import { AlertTriangle } from "@wso2/oxygen-ui-icons-react";
import { PageLayout, TextInput } from "@agent-management-platform/views";
import {
  extractServerErrorMessage,
  useGetAgentBinding,
  useListEnvironments,
  useUpdateAgentBinding,
} from "@agent-management-platform/api-client";
import {
  absoluteRouteMap,
  INPUT_LIMITS,
  type AgentBindingEnvironment,
  type AgentBindingResponse,
} from "@agent-management-platform/types";
import { useUnsavedChangesGuard } from "@agent-management-platform/shared-component";
import { useResourceAccess } from "@agent-management-platform/feature-management";
import { AgentConnectionEnvVarFields } from "./Configure/subComponents/AgentConnectionEnvVarFields";
import { CONFIGURE_TAB_PARAM } from "./configureTabs";
import {
  generateAgentBindingEnvVarNames,
  type AgentBindingEnvVarNames,
} from "./utils/envConfig";
import {
  AGENT_BINDING_ENV_VAR_KEYS,
  fromEnvVarList,
  getBindingStatusLabel,
  getEnvVarNameError,
  toEnvVarList,
} from "./utils/agentConnection";

interface BindingDraft {
  description: string;
  exposeAsEnv: boolean;
  names: AgentBindingEnvVarNames;
}

function toDraft(binding: AgentBindingResponse): BindingDraft {
  return {
    description: binding.description ?? "",
    exposeAsEnv: binding.exposeAsEnv,
    names: fromEnvVarList(
      binding.environmentVariables ?? [],
      generateAgentBindingEnvVarNames(binding.name),
    ),
  };
}

function isSameDraft(a: BindingDraft, b: BindingDraft): boolean {
  return (
    a.description === b.description &&
    a.exposeAsEnv === b.exposeAsEnv &&
    // Names are only sent, and so only matter, while the binding is exposed.
    (!a.exposeAsEnv ||
      AGENT_BINDING_ENV_VAR_KEYS.every((key) => a.names[key] === b.names[key]))
  );
}

function EnvironmentStatusChip({ environment }: { environment: AgentBindingEnvironment }) {
  const resolved = environment.status === "resolved";
  const chip = (
    <Chip
      size="small"
      variant="outlined"
      color={resolved ? "success" : "warning"}
      label={getBindingStatusLabel(environment.status)}
    />
  );
  if (resolved || !environment.reason) return chip;
  return (
    <Tooltip title={environment.reason}>
      <span>{chip}</span>
    </Tooltip>
  );
}

function MonospaceValue({ label, value }: { label: string; value?: string }) {
  if (!value) return null;
  return (
    <Typography variant="caption" color="text.secondary" component="div">
      {label}:{" "}
      <Box component="span" sx={{ fontFamily: "monospace", wordBreak: "break-all" }}>
        {value}
      </Box>
    </Typography>
  );
}

export const ViewAgentConnectionComponent = () => {
  const { orgId, projectId, agentId, configId } = useParams<{
    orgId: string;
    projectId: string;
    agentId: string;
    configId: string;
  }>();
  const { canWrite } = useResourceAccess("agent");
  const bindingParams = {
    orgName: orgId,
    projName: projectId,
    agentName: agentId,
    configId: configId ? decodeURIComponent(configId) : undefined,
  };
  const { data: binding, isLoading, isError, error } = useGetAgentBinding(bindingParams);
  const { data: environments } = useListEnvironments({ orgName: orgId });
  const updateBinding = useUpdateAgentBinding();

  // Null until the user changes something, so the form shows the server's values.
  const [draft, setDraft] = useState<BindingDraft | null>(null);
  const saved = useMemo(() => (binding ? toDraft(binding) : null), [binding]);
  const current = draft ?? saved;
  const isDirty = !!draft && !!saved && !isSameDraft(draft, saved);
  useUnsavedChangesGuard(isDirty);

  const backHref =
    orgId && projectId && agentId
      ? `${generatePath(
          absoluteRouteMap.children.org.children.projects.children.agents.children
            .configure.path,
          { orgId, projectId, agentId },
        )}?${CONFIGURE_TAB_PARAM}=agents`
      : "#";

  const getEnvDisplayName = (name: string) =>
    environments?.find((env) => env.name === name)?.displayName ?? name;

  if (isLoading) {
    return (
      <PageLayout title="Agent Connection" backHref={backHref} disableIcon>
        <Box sx={{ display: "flex", justifyContent: "center", py: 8 }}>
          <CircularProgress aria-label="Loading agent connection" />
        </Box>
      </PageLayout>
    );
  }

  if (isError || !binding || !current) {
    return (
      <PageLayout title="Agent Connection" backHref={backHref} disableIcon>
        <Alert severity="error" icon={<AlertTriangle size={18} />}>
          {extractServerErrorMessage(error) ??
            "The agent connection was not found or failed to load."}
        </Alert>
      </PageLayout>
    );
  }

  const updateDraft = (patch: Partial<BindingDraft>) =>
    setDraft({ ...current, ...patch });

  const hasEnvVarError =
    current.exposeAsEnv &&
    AGENT_BINDING_ENV_VAR_KEYS.some((key) => getEnvVarNameError(current.names[key]));

  const handleSave = () => {
    if (!draft || hasEnvVarError) return;
    updateBinding.mutate(
      {
        params: { ...bindingParams, configId: binding.uuid },
        body: {
          description: draft.description.trim(),
          exposeAsEnv: draft.exposeAsEnv,
          environmentVariables: draft.exposeAsEnv ? toEnvVarList(draft.names) : undefined,
        },
      },
      { onSuccess: () => setDraft(null) },
    );
  };

  const handleCancel = () => {
    setDraft(null);
    updateBinding.reset();
  };

  const updateErrorMessage = updateBinding.isError
    ? (extractServerErrorMessage(updateBinding.error) ??
      "Failed to update the agent connection. Please try again.")
    : undefined;

  return (
    <PageLayout
      title={binding.name}
      backHref={backHref}
      disableIcon
      backLabel="Back to configuration listing"
    >
      <Stack spacing={3}>
        <Box>
          <Typography variant="subtitle1" sx={{ mb: 1 }}>
            Target Agent
          </Typography>
          <Card variant="outlined">
            <CardContent>
              <Typography variant="body1">
                {binding.target.displayName || binding.target.agentName}
              </Typography>
              <Typography variant="body2" color="text.secondary">
                Project: {binding.target.projectName} · Agent: {binding.target.agentName}
              </Typography>
            </CardContent>
          </Card>
        </Box>

        <Box>
          <Typography variant="subtitle1" sx={{ mb: 1 }}>
            Environments
          </Typography>
          {binding.environments.length === 0 ? (
            <Typography variant="body2" color="text.secondary">
              This agent has no environments yet.
            </Typography>
          ) : (
            <ListingTable.Container>
              <ListingTable variant="table">
                <ListingTable.Head>
                  <ListingTable.Row>
                    <ListingTable.Cell width="20%">Environment</ListingTable.Cell>
                    <ListingTable.Cell width="25%">Status</ListingTable.Cell>
                    <ListingTable.Cell>Details</ListingTable.Cell>
                  </ListingTable.Row>
                </ListingTable.Head>
                <ListingTable.Body>
                  {binding.environments.map((environment) => (
                    <ListingTable.Row key={environment.name} variant="table">
                      <ListingTable.Cell>
                        <Typography variant="body2">
                          {getEnvDisplayName(environment.name)}
                        </Typography>
                      </ListingTable.Cell>
                      <ListingTable.Cell>
                        <EnvironmentStatusChip environment={environment} />
                      </ListingTable.Cell>
                      <ListingTable.Cell>
                        <MonospaceValue label="Endpoint" value={environment.url} />
                        <MonospaceValue label="Agent card" value={environment.cardUrl} />
                        {environment.status !== "resolved" && environment.reason && (
                          <Typography variant="caption" color="text.secondary" component="div">
                            {environment.reason}
                          </Typography>
                        )}
                      </ListingTable.Cell>
                    </ListingTable.Row>
                  ))}
                </ListingTable.Body>
              </ListingTable>
            </ListingTable.Container>
          )}
        </Box>

        <Box>
          <Typography variant="subtitle1" sx={{ mb: 1 }}>
            Settings
          </Typography>
          <Card variant="outlined">
            <CardContent>
              <Stack spacing={3}>
                {updateErrorMessage && (
                  <Alert
                    severity="error"
                    icon={<AlertTriangle size={18} />}
                    onClose={updateBinding.reset}
                  >
                    {updateErrorMessage}
                  </Alert>
                )}
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, xl: 8 }}>
                    <TextInput
                      label="Description (optional)"
                      value={current.description}
                      disabled={!canWrite}
                      onChange={(event) => updateDraft({ description: event.target.value })}
                      maxLength={INPUT_LIMITS.DESCRIPTION}
                      hideCharacterCount={
                        current.description.length < INPUT_LIMITS.DESCRIPTION - 100
                      }
                      placeholder="e.g. Looks up spending reports"
                      multiline
                      minRows={2}
                    />
                  </Grid>
                </Grid>
                <AgentConnectionEnvVarFields
                  exposeAsEnv={current.exposeAsEnv}
                  onExposeAsEnvChange={(exposeAsEnv) => updateDraft({ exposeAsEnv })}
                  names={current.names}
                  onNameChange={(key, value) =>
                    updateDraft({ names: { ...current.names, [key]: value } })
                  }
                  disabled={!canWrite}
                />
                {canWrite && (
                  <Box sx={{ display: "flex", gap: 1, justifyContent: "flex-start" }}>
                    <Button variant="outlined" onClick={handleCancel} disabled={!isDirty}>
                      Cancel
                    </Button>
                    <Button
                      variant="contained"
                      onClick={handleSave}
                      disabled={!isDirty || hasEnvVarError || updateBinding.isPending}
                    >
                      {updateBinding.isPending ? "Saving..." : "Save changes"}
                    </Button>
                  </Box>
                )}
              </Stack>
            </CardContent>
          </Card>
        </Box>
      </Stack>
    </PageLayout>
  );
};

export default ViewAgentConnectionComponent;
