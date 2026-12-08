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
	"gorm.io/gorm"
)

// migration061 records the agent an agent-type configuration (a binding) is bound to, in a
// side table keyed by the configuration, the same shape migration049 gave MCP connections.
//
// A binding names one target agent, picked once and resolved in every environment of the
// caller's pipeline, so the reference is environment-agnostic and lives here rather than in a
// per-environment mapping. Nothing is deployed per binding: the target is resolved at read
// time, and the variables a binding injects are the ordinary
// agent_env_config_variables_mapping rows.
//
// target_agent_uuid is the target's OpenChoreo component UUID when the binding was made.
// Agent names are reused after a delete, and a binding must not carry over to whatever agent
// takes the name next; a binding whose UUID no longer matches the live agent is unresolved.
//
// The CHECK and the composite foreign key onto (uuid, type_id) make "only an agent
// configuration has a target" the database's rule, as migration049 does for MCP. The
// uq_agent_config_uuid_type constraint it references was added by migration049.
var migration061 = migration{
	ID: 61,
	Migrate: func(db *gorm.DB) error {
		return runSQL(
			db,
			`CREATE TABLE IF NOT EXISTS agent_config_target (
				config_uuid UUID PRIMARY KEY,
				type_id INTEGER NOT NULL DEFAULT 3 CHECK (type_id = 3),
				target_project_name VARCHAR(255) NOT NULL,
				target_agent_name VARCHAR(255) NOT NULL,
				target_agent_uuid UUID NOT NULL,
				expose_as_env BOOLEAN NOT NULL DEFAULT false,
				created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

				CONSTRAINT fk_agent_target_config
					FOREIGN KEY (config_uuid, type_id)
					REFERENCES agent_configurations (uuid, type_id)
					ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_agent_config_target_target
				ON agent_config_target (target_project_name, target_agent_name)`,
		)
	},
}
