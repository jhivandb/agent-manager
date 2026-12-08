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

import type { ReactNode } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";

const mutation = { mutate: vi.fn(), isPending: false };
const emptyList = { data: { configs: [] }, isLoading: false, error: null };
const bindingList = {
  data: {
    bindings: [
      {
        uuid: "b-1",
        name: "finance-tracker",
        target: { projectName: "specialists", agentName: "finance-tracker", displayName: "Finance Tracker" },
        exposeAsEnv: true,
        environmentVariables: [],
        environments: [],
        createdAt: "2026-12-01T00:00:00Z",
      },
    ],
  },
  isLoading: false,
  error: null,
};

vi.mock("@agent-management-platform/api-client", () => ({
  ConsoleAction: { TabSwitch: "tab_switch" },
  useTrack: () => ({ track: vi.fn() }),
  useGetAgent: () => ({ data: { agentType: { type: "agent-api", subType: "chat-api" }, provisioning: { type: "internal" }, kindName: "k" } }),
  useGetAllAgentBuilds: () => ({ data: { builds: [] }, isLoading: false }),
  useGetAgentBuilds: () => ({ data: undefined, isLoading: false }),
  useListAgentModelConfigs: () => emptyList,
  useListAgentMCPConfigs: () => emptyList,
  useListAgentBindings: () => bindingList,
  useDeleteAgentModelConfig: () => mutation,
  useDeleteAgentMCPConfig: () => mutation,
  useDeleteAgentBinding: () => mutation,
}));
vi.mock("@agent-management-platform/shared-component", () => ({
  formatRelativeTime: () => "1 week ago",
  useConfirmationDialog: () => ({ addConfirmation: vi.fn() }),
}));
vi.mock("@agent-management-platform/feature-management", () => ({
  useResourceAccess: () => ({ canWrite: true }),
}));
vi.mock("@agent-management-platform/views", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@agent-management-platform/views")>()),
  PageLayout: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock("./Configure/subComponents/AddMCPToolConfigPanel", () => ({
  AddMCPToolConfigPanel: () => null,
}));
vi.mock("./Configure/subComponents/AddAgentConnectionPanel", () => ({
  AddAgentConnectionPanel: ({ open }: { open: boolean }) =>
    open ? <div>add agent connection drawer</div> : null,
}));

import { ConfigureComponent } from "./Configure.Component";

const renderPage = (search: string) =>
  render(
    <MemoryRouter initialEntries={[`/organizations/o/projects/p/agents/a/configure${search}`]}>
      <Routes>
        <Route
          path="/organizations/:orgId/projects/:projectId/agents/:agentId/configure"
          element={<ConfigureComponent />}
        />
      </Routes>
    </MemoryRouter>,
  );

describe("Configure page Agent Connections tab", () => {
  it("is offered next to the LLM and tool tabs", () => {
    renderPage("");
    expect(screen.getByRole("tab", { name: "Agent Connections" })).toBeInTheDocument();
  });

  it("lists the agent's connections with their target and exposure", () => {
    renderPage("?tab=agents");
    expect(screen.getByRole("tab", { name: "Agent Connections" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByText("finance-tracker")).toBeInTheDocument();
    expect(screen.getByText("Finance Tracker")).toBeInTheDocument();
    expect(screen.getByText("specialists")).toBeInTheDocument();
    expect(screen.getByText("Yes")).toBeInTheDocument();
  });

  it("opens the add drawer from the toolbar", () => {
    renderPage("?tab=agents");
    fireEvent.click(screen.getByRole("button", { name: "Add agent connection" }));
    expect(screen.getByText("add agent connection drawer")).toBeInTheDocument();
  });
});
