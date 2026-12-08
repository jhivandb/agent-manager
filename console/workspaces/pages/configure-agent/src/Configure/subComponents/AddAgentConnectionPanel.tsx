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

import { useEffect, useMemo, useState } from "react";
import { generatePath, useNavigate } from "react-router-dom";
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  Form,
  Grid,
  ListSubheader,
  MenuItem,
  Stack,
  Typography,
} from "@wso2/oxygen-ui";
import { AlertTriangle, Network } from "@wso2/oxygen-ui-icons-react";
import {
  DrawerContent,
  DrawerHeader,
  DrawerWrapper,
  TextInput,
} from "@agent-management-platform/views";
import {
  absoluteRouteMap,
  INPUT_LIMITS,
  type AgentSummary,
} from "@agent-management-platform/types";
import {
  extractServerErrorMessage,
  useCreateAgentBinding,
  useListAgentBindings,
  useListOrgAgents,
} from "@agent-management-platform/api-client";
import { useUnsavedChangesGuard } from "@agent-management-platform/shared-component";
import { ConfigNameSection } from "./ConfigNameSection";
import { AgentConnectionEnvVarFields } from "./AgentConnectionEnvVarFields";
import {
  generateAgentBindingEnvVarNames,
  generateUniqueConfigName,
  type AgentBindingEnvVarNames,
} from "../../utils/envConfig";
import {
  AGENT_BINDING_ENV_VAR_KEYS,
  getBindingNameError,
  getEnvVarNameError,
  toEnvVarList,
} from "../../utils/agentConnection";

export interface AddAgentConnectionPanelProps {
  open: boolean;
  orgId?: string;
  projectId?: string;
  agentId?: string;
  /** Called on Cancel/close and after a successful create. */
  onClose: () => void;
}

// Agent names cannot contain a slash, so this key is unambiguous.
const targetKey = (agent: Pick<AgentSummary, "projectName" | "name">) =>
  `${agent.projectName}/${agent.name}`;

/**
 * Connects the agent to another agent of the organization. The org-wide agent list
 * does not say which agents serve A2A, so every other agent is offered and the
 * service's refusal of a non-A2A target is shown inline.
 */
export function AddAgentConnectionPanel({
  open,
  orgId,
  projectId,
  agentId,
  onClose,
}: AddAgentConnectionPanelProps) {
  const navigate = useNavigate();
  const {
    data: orgAgentsData,
    isLoading: isLoadingAgents,
    isError: isAgentsError,
    refetch: refetchAgents,
  } = useListOrgAgents({ orgName: orgId });
  const { data: existingBindings } = useListAgentBindings(
    { orgName: orgId, projName: projectId, agentName: agentId },
    { limit: 100, offset: 0 },
  );
  const createBinding = useCreateAgentBinding();

  const [selectedTargetKey, setSelectedTargetKey] = useState("");
  const [name, setName] = useState("");
  const [nameEdited, setNameEdited] = useState(false);
  const [description, setDescription] = useState("");
  const [exposeAsEnv, setExposeAsEnv] = useState(true);
  const [envVarNames, setEnvVarNames] = useState<AgentBindingEnvVarNames>(() =>
    generateAgentBindingEnvVarNames(""),
  );
  const [envVarNamesEdited, setEnvVarNamesEdited] = useState(false);

  const resetCreateBinding = createBinding.reset;
  // Reset to a clean slate every time the drawer opens.
  useEffect(() => {
    if (!open) return;
    setSelectedTargetKey("");
    setName("");
    setNameEdited(false);
    setDescription("");
    setExposeAsEnv(true);
    setEnvVarNames(generateAgentBindingEnvVarNames(""));
    setEnvVarNamesEdited(false);
    resetCreateBinding();
  }, [open, resetCreateBinding]);

  // Every agent of the org but this one, grouped by project.
  const targetsByProject = useMemo(() => {
    const groups = new Map<string, AgentSummary[]>();
    for (const agent of orgAgentsData?.agents ?? []) {
      if (agent.projectName === projectId && agent.name === agentId) continue;
      const group = groups.get(agent.projectName) ?? [];
      group.push(agent);
      groups.set(agent.projectName, group);
    }
    return [...groups.values()];
  }, [orgAgentsData, projectId, agentId]);

  const selectedTarget = useMemo(
    () =>
      targetsByProject
        .flat()
        .find((agent) => targetKey(agent) === selectedTargetKey) ?? null,
    [targetsByProject, selectedTargetKey],
  );

  const existingNames = useMemo(
    () => (existingBindings?.bindings ?? []).map((binding) => binding.name),
    [existingBindings],
  );

  const handleTargetChange = (key: string) => {
    setSelectedTargetKey(key);
    if (nameEdited) return;
    const target = targetsByProject.flat().find((agent) => targetKey(agent) === key);
    const suggested = target
      ? generateUniqueConfigName(target.name, "agent", existingNames)
      : "";
    setName(suggested);
    if (!envVarNamesEdited) setEnvVarNames(generateAgentBindingEnvVarNames(suggested));
  };

  const handleNameChange = (value: string) => {
    setNameEdited(true);
    setName(value);
    if (!envVarNamesEdited) setEnvVarNames(generateAgentBindingEnvVarNames(value));
  };

  const nameError = name ? getBindingNameError(name) : undefined;
  const hasEnvVarError =
    exposeAsEnv &&
    AGENT_BINDING_ENV_VAR_KEYS.some((key) => getEnvVarNameError(envVarNames[key]));

  const isDirty = open && (selectedTargetKey !== "" || description.trim() !== "");
  const { allowNavigation } = useUnsavedChangesGuard(isDirty);

  const canSave =
    !!selectedTarget &&
    !getBindingNameError(name) &&
    !hasEnvVarError &&
    !createBinding.isPending;

  const handleSave = () => {
    if (!orgId || !projectId || !agentId || !selectedTarget || !canSave) return;
    createBinding.mutate(
      {
        params: { orgName: orgId, projName: projectId, agentName: agentId },
        body: {
          name: name.trim(),
          description: description.trim() || undefined,
          target: {
            projectName: selectedTarget.projectName,
            agentName: selectedTarget.name,
          },
          exposeAsEnv,
          environmentVariables: exposeAsEnv ? toEnvVarList(envVarNames) : undefined,
        },
      },
      {
        onSuccess: (data) => {
          onClose();
          if (!data?.uuid) return;
          allowNavigation(() =>
            navigate(
              generatePath(
                absoluteRouteMap.children.org.children.projects.children.agents
                  .children.configure.children.agentConnections.children.view.path,
                {
                  orgId,
                  projectId,
                  agentId,
                  configId: encodeURIComponent(data.uuid),
                },
              ),
            ),
          );
        },
      },
    );
  };

  const createErrorMessage = createBinding.isError
    ? (extractServerErrorMessage(createBinding.error) ??
      "Failed to add the agent connection. Please try again.")
    : undefined;

  const renderTargetPicker = () => {
    if (isLoadingAgents) {
      return (
        <Box sx={{ display: "flex", justifyContent: "center", py: 3 }}>
          <CircularProgress size={24} aria-label="Loading agents" />
        </Box>
      );
    }
    if (isAgentsError) {
      return (
        <Alert
          severity="error"
          action={
            <Button color="inherit" size="small" onClick={() => refetchAgents()}>
              Retry
            </Button>
          }
        >
          Couldn&apos;t load the organization&apos;s agents.
        </Alert>
      );
    }
    if (targetsByProject.length === 0) {
      return (
        <Alert severity="info">
          There are no other agents in this organization to connect to.
        </Alert>
      );
    }
    return (
      <TextInput
        select
        label="Agent"
        value={selectedTargetKey}
        onChange={(event) => handleTargetChange(event.target.value)}
      >
        {targetsByProject.flatMap((agents) => [
          <ListSubheader key={`project-${agents[0].projectName}`}>
            {agents[0].projectDisplayName || agents[0].projectName}
          </ListSubheader>,
          ...agents.map((agent) => (
            <MenuItem key={targetKey(agent)} value={targetKey(agent)}>
              {agent.displayName || agent.name}
            </MenuItem>
          )),
        ])}
      </TextInput>
    );
  };

  return (
    <DrawerWrapper open={open} onClose={onClose} minWidth={640}>
      <DrawerHeader
        icon={<Network size={24} />}
        title="Add Agent Connection"
        onClose={onClose}
      />
      <DrawerContent>
        <Stack spacing={3}>
          {createErrorMessage ? (
            <Alert
              severity="error"
              icon={<AlertTriangle size={18} />}
              onClose={createBinding.reset}
            >
              {createErrorMessage}
            </Alert>
          ) : null}

          <Form.Section>
            <Form.Subheader>Target Agent</Form.Subheader>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
              Choose an A2A agent from any project in this organization.
            </Typography>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, xl: 8 }}>{renderTargetPicker()}</Grid>
            </Grid>
          </Form.Section>

          <ConfigNameSection
            value={name}
            onChange={handleNameChange}
            description="A name for this connection. The default variable names derive from it."
            placeholder="e.g. finance-tracker"
            error={nameError}
          />

          <Grid container spacing={2}>
            <Grid size={{ xs: 12, xl: 8 }}>
              <TextInput
                label="Description (optional)"
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                maxLength={INPUT_LIMITS.DESCRIPTION}
                hideCharacterCount={description.length < INPUT_LIMITS.DESCRIPTION - 100}
                placeholder="e.g. Looks up spending reports"
                multiline
                minRows={2}
              />
            </Grid>
          </Grid>

          <AgentConnectionEnvVarFields
            exposeAsEnv={exposeAsEnv}
            onExposeAsEnvChange={setExposeAsEnv}
            names={envVarNames}
            onNameChange={(key, value) => {
              setEnvVarNamesEdited(true);
              setEnvVarNames((prev) => ({ ...prev, [key]: value }));
            }}
          />

          <Box sx={{ display: "flex", gap: 1, justifyContent: "flex-start" }}>
            <Button variant="outlined" onClick={onClose}>
              Cancel
            </Button>
            <Button variant="contained" onClick={handleSave} disabled={!canSave}>
              {createBinding.isPending ? "Adding..." : "Add connection"}
            </Button>
          </Box>
        </Stack>
      </DrawerContent>
    </DrawerWrapper>
  );
}

export default AddAgentConnectionPanel;
