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

import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mutate = vi.fn();
const createResult = {
  mutate,
  reset: vi.fn(),
  isPending: false,
  isError: false,
  error: null as unknown,
};
const orgAgents = {
  data: {
    agents: [
      { name: "caller", displayName: "Caller", projectName: "p1", projectDisplayName: "P1" },
      {
        name: "finance-tracker",
        displayName: "Finance Tracker",
        projectName: "specialists",
        projectDisplayName: "Specialists",
      },
    ],
  },
  isLoading: false,
  isError: false,
  refetch: vi.fn(),
};

vi.mock("@agent-management-platform/api-client", () => ({
  extractServerErrorMessage: (error: { message?: string }) => error?.message,
  useCreateAgentBinding: () => createResult,
  useListAgentBindings: () => ({ data: { bindings: [] } }),
  useListOrgAgents: () => orgAgents,
}));
vi.mock("@agent-management-platform/shared-component", () => ({
  useUnsavedChangesGuard: () => ({ allowNavigation: (fn: () => void) => fn() }),
}));

import { AddAgentConnectionPanel } from "./AddAgentConnectionPanel";

const renderPanel = () =>
  render(
    <MemoryRouter>
      <AddAgentConnectionPanel open orgId="org" projectId="p1" agentId="caller" onClose={vi.fn()} />
    </MemoryRouter>,
  );

const pickTarget = (name: string) => {
  fireEvent.mouseDown(screen.getByRole("combobox"));
  fireEvent.click(within(screen.getByRole("listbox")).getByText(name));
};

beforeEach(() => {
  mutate.mockClear();
  createResult.isError = false;
  createResult.error = null;
});

describe("AddAgentConnectionPanel", () => {
  it("offers every other agent of the org, not the caller itself", () => {
    renderPanel();
    fireEvent.mouseDown(screen.getByRole("combobox"));
    const listbox = screen.getByRole("listbox");
    expect(within(listbox).getByText("Finance Tracker")).toBeInTheDocument();
    expect(within(listbox).getByText("Specialists")).toBeInTheDocument();
    expect(within(listbox).queryByText("Caller")).not.toBeInTheDocument();
  });

  it("prefills the name and variable names from the target and submits them", () => {
    renderPanel();
    pickTarget("Finance Tracker");

    expect(screen.getByDisplayValue("finance-tracker")).toBeInTheDocument();
    expect(screen.getByLabelText("URL variable name")).toHaveValue("FINANCE_TRACKER_URL");
    expect(screen.getByLabelText("Card URL variable name")).toHaveValue(
      "FINANCE_TRACKER_CARD_URL",
    );

    fireEvent.click(screen.getByRole("button", { name: "Add connection" }));
    expect(mutate).toHaveBeenCalledWith(
      {
        params: { orgName: "org", projName: "p1", agentName: "caller" },
        body: {
          name: "finance-tracker",
          description: undefined,
          target: { projectName: "specialists", agentName: "finance-tracker" },
          exposeAsEnv: true,
          environmentVariables: [
            { key: "url", name: "FINANCE_TRACKER_URL" },
            { key: "cardurl", name: "FINANCE_TRACKER_CARD_URL" },
          ],
        },
      },
      expect.anything(),
    );
  });

  it("keeps the variable names in step with a renamed connection", () => {
    renderPanel();
    pickTarget("Finance Tracker");
    fireEvent.change(screen.getByDisplayValue("finance-tracker"), {
      target: { value: "ledger" },
    });
    expect(screen.getByLabelText("URL variable name")).toHaveValue("LEDGER_URL");
    expect(screen.getByLabelText("Card URL variable name")).toHaveValue("LEDGER_CARD_URL");
  });

  it("sends no variable names when the switch is off", () => {
    renderPanel();
    pickTarget("Finance Tracker");
    fireEvent.click(screen.getByRole("switch", { name: "Expose as environment variables" }));
    expect(screen.queryByLabelText("URL variable name")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Add connection" }));
    const { body } = mutate.mock.calls[0][0];
    expect(body.exposeAsEnv).toBe(false);
    expect(body.environmentVariables).toBeUndefined();
  });

  it("shows the service's refusal inline", () => {
    createResult.isError = true;
    createResult.error = Object.assign(
      new Error("finance-tracker must use OAuth security with the environment's identity provider in production"),
      { status: 400 },
    );
    renderPanel();
    expect(
      screen.getByText(
        "finance-tracker must use OAuth security with the environment's identity provider in production",
      ),
    ).toBeInTheDocument();
  });
});
