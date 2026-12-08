//go:build integration

// Copyright (c) 2026, Choreo Labs LLC. (https://choreolabs.com).
//
// Choreo Labs licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package dbmigrations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func seedAgentConfiguration(t *testing.T, g *gorm.DB, typeID int) uuid.UUID {
	t.Helper()
	id := uuid.New()
	exec(t, g, `INSERT INTO agent_configurations (uuid, name, agent_id, type_id, ou_id, project_name)
		VALUES (?, ?, 'caller', ?, 'org-061', 'default')`, id, "cfg-"+id.String()[:8], typeID)
	return id
}

func insertAgentTarget(g *gorm.DB, configUUID uuid.UUID, typeID int) error {
	return g.Exec(`INSERT INTO agent_config_target
		(config_uuid, type_id, target_project_name, target_agent_name, target_agent_uuid, expose_as_env)
		VALUES (?, ?, 'specialists', 'finance-tracker', ?, true)`, configUUID, typeID, uuid.New()).Error
}

func TestMigration061_AgentTargetOnlyOnAgentConfigurations(t *testing.T) {
	g := scratchDatabase(t)
	require.NoError(t, migrateTo(g, 61))

	agentConfig := seedAgentConfiguration(t, g, 3)
	require.NoError(t, insertAgentTarget(g, agentConfig, 3))

	mcpConfig := seedAgentConfiguration(t, g, 2)
	assert.Error(t, insertAgentTarget(g, mcpConfig, 2), "the CHECK must refuse a non-agent type")
	assert.Error(t, insertAgentTarget(g, mcpConfig, 3), "the composite key must refuse a target on an MCP configuration")
}

func TestMigration061_TargetGoesWithItsConfiguration(t *testing.T) {
	g := scratchDatabase(t)
	require.NoError(t, migrateTo(g, 61))

	config := seedAgentConfiguration(t, g, 3)
	require.NoError(t, insertAgentTarget(g, config, 3))
	exec(t, g, `DELETE FROM agent_configurations WHERE uuid = ?`, config)

	var count int64
	require.NoError(t, g.Table("agent_config_target").Where("config_uuid = ?", config).Count(&count).Error)
	assert.Zero(t, count)
}

func TestMigration061_IsRerunnable(t *testing.T) {
	g := scratchDatabase(t)
	require.NoError(t, migrateTo(g, 61))
	config := seedAgentConfiguration(t, g, 3)
	require.NoError(t, insertAgentTarget(g, config, 3))

	require.NoError(t, migration061.Migrate(g))

	var count int64
	require.NoError(t, g.Table("agent_config_target").Where("config_uuid = ?", config).Count(&count).Error)
	assert.EqualValues(t, 1, count)
}
