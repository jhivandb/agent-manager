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

const mutate = vi.fn();
const bindingResult = {
  data: {
    uuid: "b-1",
    name: "finance-tracker",
    agentId: "caller",
    projectName: "p1",
    target: { projectName: "specialists", agentName: "finance-tracker", displayName: "Finance Tracker" },
    exposeAsEnv: true,
    environmentVariables: [
      { key: "url", name: "FINANCE_URL" },
      { key: "cardurl", name: "FINANCE_CARD_URL" },
    ],
    environments: [
      {
        name: "dev",
        status: "resolved",
        url: "https://gw.dev/specialists/finance-tracker",
        cardUrl: "https://gw.dev/specialists/finance-tracker/.well-known/agent-card.json",
      },
      {
        name: "prod",
        status: "targetNotOAuth",
        reason: "finance-tracker must use OAuth security in production",
      },
    ],
    createdAt: "2026-12-01T00:00:00Z",
    updatedAt: "2026-12-01T00:00:00Z",
  },
  isLoading: false,
  isError: false,
  error: null,
};
const envsResult = {
  data: [
    { name: "dev", displayName: "Development" },
    { name: "prod", displayName: "Production" },
  ],
};
const updateResult = { mutate, reset: vi.fn(), isPending: false, isError: false, error: null };

vi.mock("@agent-management-platform/api-client", () => ({
  extractServerErrorMessage: (error: { message?: string }) => error?.message,
  useGetAgentBinding: () => bindingResult,
  useListEnvironments: () => envsResult,
  useUpdateAgentBinding: () => updateResult,
}));
vi.mock("@agent-management-platform/shared-component", () => ({
  useUnsavedChangesGuard: () => ({ allowNavigation: (fn: () => void) => fn() }),
}));
vi.mock("@agent-management-platform/feature-management", () => ({
  useResourceAccess: () => ({ canWrite: true }),
}));
vi.mock("@agent-management-platform/views", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@agent-management-platform/views")>()),
  PageLayout: ({ title, children }: { title: string; children: ReactNode }) => (
    <>
      <h1>{title}</h1>
      {children}
    </>
  ),
}));

import { ViewAgentConnectionComponent } from "./ViewAgentConnection.Component";

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={["/organizations/o/projects/p1/agents/caller/connections/b-1"]}>
      <Routes>
        <Route
          path="/organizations/:orgId/projects/:projectId/agents/:agentId/connections/:configId"
          element={<ViewAgentConnectionComponent />}
        />
      </Routes>
    </MemoryRouter>,
  );

describe("ViewAgentConnectionComponent", () => {
  it("shows the target and a status chip per environment", () => {
    renderPage();
    expect(screen.getByRole("heading", { name: "finance-tracker" })).toBeInTheDocument();
    expect(screen.getByText("Finance Tracker")).toBeInTheDocument();
    expect(screen.getByText("Development")).toBeInTheDocument();
    expect(screen.getByText("Production")).toBeInTheDocument();
    expect(screen.getByText("Reachable")).toBeInTheDocument();
    expect(screen.getByText("Target not using OAuth")).toBeInTheDocument();
    expect(
      screen.getByText("finance-tracker must use OAuth security in production"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("https://gw.dev/specialists/finance-tracker"),
    ).toBeInTheDocument();
  });

  it("saves renamed variables and the switch with PUT", () => {
    renderPage();
    expect(screen.getByLabelText("URL variable name")).toHaveValue("FINANCE_URL");
    fireEvent.change(screen.getByLabelText("URL variable name"), {
      target: { value: "LEDGER_URL" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    expect(mutate).toHaveBeenCalledWith(
      {
        params: { orgName: "o", projName: "p1", agentName: "caller", configId: "b-1" },
        body: {
          description: "",
          exposeAsEnv: true,
          environmentVariables: [
            { key: "url", name: "LEDGER_URL" },
            { key: "cardurl", name: "FINANCE_CARD_URL" },
          ],
        },
      },
      expect.anything(),
    );

    mutate.mockClear();
    fireEvent.click(screen.getByRole("switch", { name: "Expose as environment variables" }));
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    expect(mutate.mock.calls[0][0].body).toEqual({
      description: "",
      exposeAsEnv: false,
      environmentVariables: undefined,
    });
  });
});
