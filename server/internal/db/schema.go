package db

// coreSchemaSQL defines all 16 core tables + demo SQL analytics tables for SE-001.
// Uses portable SQL compatible with both SQLite WAL (zero-CGO default) and PostgreSQL 17.
const coreSchemaSQL = `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	username TEXT UNIQUE NOT NULL,
	display_name TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'user',
	dept TEXT NOT NULL DEFAULT '',
	password_hash TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'active',
	token_invalid_before BIGINT NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS login_sessions(jti TEXT PRIMARY KEY,user_id TEXT NOT NULL,label TEXT NOT NULL,scope TEXT NOT NULL,issued BIGINT NOT NULL,expires BIGINT NOT NULL);
CREATE TABLE IF NOT EXISTS revoked_tokens (
	jti TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	expires_at BIGINT NOT NULL,
	revoked_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS employees (
	id TEXT PRIMARY KEY,
	badge TEXT UNIQUE NOT NULL,
	name TEXT NOT NULL,
	category TEXT NOT NULL,
	role TEXT NOT NULL,
	archetype TEXT NOT NULL,
	template TEXT NOT NULL DEFAULT 'rag_agent',
	execution_mode TEXT NOT NULL DEFAULT 'builtin_eino',
	network_zone TEXT NOT NULL DEFAULT 'default',
	icon TEXT NOT NULL DEFAULT 'spark',
	color TEXT NOT NULL DEFAULT '#2dd4bf',
	duty TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT '共创中',
	supervisor TEXT NOT NULL DEFAULT '待认领',
	co_creator TEXT NOT NULL DEFAULT '待确认',
	model TEXT NOT NULL DEFAULT 'deepseek-v3.2',
	eino_mode TEXT NOT NULL DEFAULT 'ReAct',
	active_revision_id TEXT NOT NULL DEFAULT '',
	active_revision_ver TEXT NOT NULL DEFAULT 'v1.0',
	monthly_token_limit BIGINT NOT NULL DEFAULT 1000000,
	used_tokens BIGINT NOT NULL DEFAULT 0,
	spend_month TEXT NOT NULL DEFAULT '',
	pause_reason TEXT NOT NULL DEFAULT '',
	closed_loop_rate INTEGER NOT NULL DEFAULT 0,
	human_intervention_rate INTEGER NOT NULL DEFAULT 0,
	avg_duration_sec REAL NOT NULL DEFAULT 0,
	tasks_completed INTEGER NOT NULL DEFAULT 0,
	guardrails_json TEXT NOT NULL DEFAULT '[]',
	skills_json TEXT NOT NULL DEFAULT '[]',
	tools_allowlist_json TEXT NOT NULL DEFAULT '[]',
	knowledge_buckets_json TEXT NOT NULL DEFAULT '[]',
	routines_json TEXT NOT NULL DEFAULT '[]',
	sample_prompt TEXT NOT NULL DEFAULT '',
	yaml_spec TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS employee_revisions (
	id TEXT PRIMARY KEY,
	employee_id TEXT NOT NULL,
	ver TEXT NOT NULL,
	yaml_spec TEXT NOT NULL,
	author TEXT NOT NULL,
	note TEXT NOT NULL,
	created_at TEXT NOT NULL,
	UNIQUE(employee_id, ver)
);

CREATE TABLE IF NOT EXISTS tasks (
	id TEXT PRIMARY KEY,
	employee_id TEXT NOT NULL,
	revision_id TEXT NOT NULL DEFAULT '',
	revision_ver TEXT NOT NULL DEFAULT 'v1.0',
	execution_mode TEXT NOT NULL DEFAULT 'builtin_eino',
	network_zone TEXT NOT NULL DEFAULT 'default',
	runner_id TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL,
	prompt TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'todo',
	priority TEXT NOT NULL DEFAULT 'medium',
	trigger_source TEXT NOT NULL DEFAULT '人工指派',
	requester_id TEXT NOT NULL DEFAULT 'u-admin',
	requester_name TEXT NOT NULL DEFAULT '林工（架构主管）',
	requester_role TEXT NOT NULL DEFAULT '业务发起人',
	checkpoint_id TEXT NOT NULL DEFAULT '',
	duration_sec REAL NOT NULL DEFAULT 0,
	total_tokens BIGINT NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plans (id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, definition TEXT NOT NULL, enabled INTEGER NOT NULL, due BIGINT NOT NULL, hook_hash TEXT NOT NULL, archived_at TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS plan_results (plan_id TEXT NOT NULL,event_key TEXT NOT NULL,retryable INTEGER NOT NULL,output TEXT NOT NULL,model TEXT NOT NULL,input_tokens BIGINT NOT NULL,output_tokens BIGINT NOT NULL,PRIMARY KEY(plan_id,event_key));
CREATE TABLE IF NOT EXISTS plan_runs (plan_id TEXT NOT NULL,event_key TEXT NOT NULL,started TEXT NOT NULL,task_id TEXT NOT NULL DEFAULT '',outcome TEXT NOT NULL, PRIMARY KEY(plan_id,event_key));
CREATE TABLE IF NOT EXISTS work_items (id TEXT PRIMARY KEY, kind TEXT NOT NULL, project_id TEXT NOT NULL, owner_id TEXT NOT NULL, version INTEGER NOT NULL, modified TEXT NOT NULL, payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS work_revisions (item_id TEXT NOT NULL, version INTEGER NOT NULL, actor TEXT NOT NULL, modified TEXT NOT NULL, payload TEXT NOT NULL, PRIMARY KEY(item_id,version));
CREATE TABLE IF NOT EXISTS work_files(id TEXT PRIMARY KEY,item_id TEXT NOT NULL,user_id TEXT NOT NULL,name TEXT NOT NULL,mime TEXT NOT NULL,size_bytes BIGINT NOT NULL,content BYTEA NOT NULL,created_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS work_files_item ON work_files(item_id);
CREATE INDEX IF NOT EXISTS work_files_user ON work_files(user_id);
CREATE TABLE IF NOT EXISTS private_chats(id TEXT PRIMARY KEY,user_id TEXT NOT NULL,employee_id TEXT NOT NULL,title TEXT NOT NULL,version INTEGER NOT NULL,modified TEXT NOT NULL,pinned INTEGER NOT NULL DEFAULT 0,archived INTEGER NOT NULL DEFAULT 0,lease BIGINT NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS private_turns(chat_id TEXT NOT NULL,version INTEGER NOT NULL,prompt TEXT NOT NULL,answer TEXT NOT NULL,model TEXT NOT NULL,at_time TEXT NOT NULL,PRIMARY KEY(chat_id,version));
CREATE TABLE IF NOT EXISTS employee_archives(id TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS work_preferences (item_id TEXT NOT NULL,user_id TEXT NOT NULL,payload TEXT NOT NULL, PRIMARY KEY(item_id,user_id));
CREATE TABLE IF NOT EXISTS inbox_reads (task_id TEXT NOT NULL, user_id TEXT NOT NULL, seq INTEGER NOT NULL, PRIMARY KEY(task_id,user_id));
CREATE TABLE IF NOT EXISTS task_messages (task_id TEXT NOT NULL, seq INTEGER NOT NULL, run_id TEXT NOT NULL, speaker TEXT NOT NULL, body TEXT NOT NULL, created_at TEXT NOT NULL, PRIMARY KEY(task_id,seq));
CREATE TABLE IF NOT EXISTS resource_profiles (kind TEXT NOT NULL, name TEXT NOT NULL, body TEXT NOT NULL, created_at TEXT NOT NULL, archived_at TEXT NOT NULL DEFAULT '', PRIMARY KEY(kind,name));
CREATE TABLE IF NOT EXISTS run_contexts (run_id TEXT PRIMARY KEY,task_id TEXT NOT NULL,selection TEXT NOT NULL,goal TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS task_resources (task_id TEXT PRIMARY KEY, selection TEXT NOT NULL);

CREATE TABLE IF NOT EXISTS task_runs (
	id TEXT PRIMARY KEY,
	task_id TEXT NOT NULL,
	employee_id TEXT NOT NULL,
	revision_ver TEXT NOT NULL DEFAULT 'v1.0',
	checkpoint_id TEXT NOT NULL DEFAULT '',
	attempt INTEGER NOT NULL DEFAULT 1,
	status TEXT NOT NULL DEFAULT 'running',
	model TEXT NOT NULL DEFAULT '',
	prompt_tokens BIGINT NOT NULL DEFAULT 0,
	completion_tokens BIGINT NOT NULL DEFAULT 0,
	cost_cents BIGINT NOT NULL DEFAULT 0,
	error_msg TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL,
	finished_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS trace_events (
	id TEXT PRIMARY KEY,
	run_id TEXT NOT NULL,
	task_id TEXT NOT NULL,
	seq INTEGER NOT NULL,
	step_name TEXT NOT NULL,
	kind TEXT NOT NULL,
	latency_ms BIGINT NOT NULL DEFAULT 0,
	tokens BIGINT NOT NULL DEFAULT 0,
	detail TEXT NOT NULL DEFAULT '',
	io_json TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS eino_checkpoints (
	checkpoint_id TEXT PRIMARY KEY,
	task_id TEXT NOT NULL DEFAULT '',
	schema_version TEXT NOT NULL DEFAULT 'v1',
	payload_bytes BLOB NOT NULL,
	expires_at TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS approvals (
	id TEXT PRIMARY KEY,
	task_id TEXT NOT NULL,
	run_id TEXT NOT NULL DEFAULT '',
	employee_id TEXT NOT NULL,
	checkpoint_id TEXT NOT NULL DEFAULT '',
	interrupt_id TEXT NOT NULL DEFAULT '',
	original_requester_id TEXT NOT NULL,
	original_requester_name TEXT NOT NULL,
	requester_role TEXT NOT NULL DEFAULT '',
	tool_name TEXT NOT NULL,
	risk_level TEXT NOT NULL DEFAULT '中危',
	summary TEXT NOT NULL DEFAULT '',
	redacted_args_json TEXT NOT NULL DEFAULT '{}',
	edited_args_json TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'pending',
	decision_note TEXT NOT NULL DEFAULT '',
	decided_by TEXT NOT NULL DEFAULT '',
	decided_at TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS artifacts (
	id TEXT PRIMARY KEY,
	task_id TEXT NOT NULL,
	employee_id TEXT NOT NULL,
	type TEXT NOT NULL,
	title TEXT NOT NULL,
	payload_json TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	updated_by TEXT NOT NULL DEFAULT 'system',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS mcp_connectors (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	proto TEXT NOT NULL,
	endpoint TEXT NOT NULL DEFAULT '',
	auth_label TEXT NOT NULL,
	mode_label TEXT NOT NULL,
	qps_label TEXT NOT NULL DEFAULT '0 次/日',
	enabled INTEGER NOT NULL DEFAULT 1,
	tools_json TEXT NOT NULL DEFAULT '[]',
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS knowledge_chunks (
	id TEXT PRIMARY KEY,
	bucket_id TEXT NOT NULL,
	doc_name TEXT NOT NULL,
	ref TEXT NOT NULL,
	chunk_text TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS redaction_rules (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	pattern TEXT NOT NULL,
	replacement TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	hits_today BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS audit_logs (
	id TEXT PRIMARY KEY,
	actor_id TEXT NOT NULL,
	actor_name TEXT NOT NULL,
	action TEXT NOT NULL,
	resource_type TEXT NOT NULL,
	resource_id TEXT NOT NULL,
	detail TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS im_bindings (
	id TEXT PRIMARY KEY,
	channel TEXT NOT NULL,
	name TEXT NOT NULL,
	app_or_bot_id TEXT NOT NULL,
	external_tenant_key TEXT NOT NULL DEFAULT '',
	secret_ref TEXT NOT NULL DEFAULT '',
	route_mode TEXT NOT NULL DEFAULT 'hub',
	default_employee_id TEXT NOT NULL DEFAULT 'se-008',
	enabled INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'ready',
	last_event_at TEXT NOT NULL DEFAULT '',
	messages_received BIGINT NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS im_user_identities (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	channel TEXT NOT NULL,
	external_account_scope TEXT NOT NULL,
	external_user_id TEXT NOT NULL,
	display_name_cache TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT '',
	UNIQUE(channel, external_account_scope, external_user_id)
);

CREATE TABLE IF NOT EXISTS im_inbox_events (
	id TEXT PRIMARY KEY,
	binding_id TEXT NOT NULL,
	external_msg_id TEXT NOT NULL,
	chat_id TEXT NOT NULL DEFAULT '',
	chat_type TEXT NOT NULL DEFAULT 'group',
	sender_ext_id TEXT NOT NULL DEFAULT '',
	text_body TEXT NOT NULL DEFAULT '',
	task_id TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'accepted',
	received_at TEXT NOT NULL,
	UNIQUE(binding_id, external_msg_id)
);

CREATE TABLE IF NOT EXISTS runners (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'local_daemon',
	network_zone TEXT NOT NULL DEFAULT 'default',
	capabilities_json TEXT NOT NULL DEFAULT '[]',
	status TEXT NOT NULL DEFAULT 'offline',
	owner_user_id TEXT NOT NULL DEFAULT '',
	token_hash TEXT NOT NULL DEFAULT '',
	public_key TEXT NOT NULL DEFAULT '',
	key_fingerprint TEXT NOT NULL DEFAULT '',
	os_arch TEXT NOT NULL DEFAULT '',
	agent_version TEXT NOT NULL DEFAULT '',
	visibility TEXT NOT NULL DEFAULT 'owner_only',
	shared_with_json TEXT NOT NULL DEFAULT '[]',
	max_concurrent_tasks INTEGER NOT NULL DEFAULT 2,
	e2ee_enabled INTEGER NOT NULL DEFAULT 0,
	health_state TEXT NOT NULL DEFAULT 'offline',
	lease_expires_at TEXT NOT NULL DEFAULT '',
	local_ui_url TEXT NOT NULL DEFAULT '',
	last_heartbeat_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS runner_enroll_tokens (
	id TEXT PRIMARY KEY,
	token_hash TEXT UNIQUE NOT NULL,
	owner_user_id TEXT NOT NULL,
	network_zone TEXT NOT NULL DEFAULT 'default',
	default_visibility TEXT NOT NULL DEFAULT 'owner_only',
	ttl_seconds INTEGER NOT NULL DEFAULT 0,
	expires_at TEXT NOT NULL,
	consumed_at TEXT NOT NULL DEFAULT '',
	consumed_runner_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS runner_mcp_servers (
	id TEXT PRIMARY KEY,
	runner_id TEXT NOT NULL,
	mcp_name TEXT NOT NULL,
	transport TEXT NOT NULL DEFAULT 'stdio',
	lifecycle TEXT NOT NULL DEFAULT 'on_demand',
	tools_schema_json TEXT NOT NULL DEFAULT '[]',
	policies_json TEXT NOT NULL DEFAULT '{}',
	health_status TEXT NOT NULL DEFAULT 'online',
	last_probe_at TEXT NOT NULL DEFAULT '',
	last_error TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	updated_at TEXT NOT NULL,
	UNIQUE(runner_id, mcp_name)
);

CREATE TABLE IF NOT EXISTS app_settings (
	k TEXT PRIMARY KEY,
	v TEXT NOT NULL
);

-- Demo enterprise analytics tables for SE-001 SQL 工程师 REAL read-only SQL execution
CREATE TABLE IF NOT EXISTS dwd_contract_signed (
	contract_id TEXT PRIMARY KEY,
	region_name TEXT NOT NULL,
	customer_alias TEXT NOT NULL,
	sign_date TEXT NOT NULL,
	contract_amount REAL NOT NULL
);

CREATE TABLE IF NOT EXISTS dwd_payment_receipt (
	receipt_id TEXT PRIMARY KEY,
	contract_id TEXT NOT NULL,
	paid_date TEXT NOT NULL,
	paid_amount REAL NOT NULL,
	status TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS factories (
	id TEXT PRIMARY KEY,
	code TEXT UNIQUE NOT NULL,
	name TEXT NOT NULL,
	region TEXT NOT NULL DEFAULT '华东',
	color TEXT NOT NULL DEFAULT '#0c3b4c',
	status TEXT NOT NULL DEFAULT 'active',
	cloned_from TEXT NOT NULL DEFAULT '',
	model_url TEXT NOT NULL DEFAULT '',
	model_name TEXT NOT NULL DEFAULT '',
	model_ready INTEGER NOT NULL DEFAULT 0,
	checklist_json TEXT NOT NULL DEFAULT '',
	blueprint_json TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS factory_members (
	factory_id TEXT NOT NULL,
	user_id TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT '共创者',
	dept TEXT NOT NULL DEFAULT '',
	im_bound TEXT NOT NULL DEFAULT '未映射',
	created_at TEXT NOT NULL,
	PRIMARY KEY(factory_id, user_id)
);

CREATE TABLE IF NOT EXISTS runner_agent_instances (
	id TEXT PRIMARY KEY,
	runner_id TEXT NOT NULL,
	agent_key TEXT NOT NULL,
	name TEXT NOT NULL,
	handle TEXT NOT NULL DEFAULT '',
	version TEXT NOT NULL DEFAULT '',
	cmd TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'unknown',
	enabled INTEGER NOT NULL DEFAULT 1,
	slots INTEGER NOT NULL DEFAULT 1,
	active_slots INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	reported_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT '',
	UNIQUE(runner_id, agent_key, handle)
);

CREATE TABLE IF NOT EXISTS agent_catalog (
	agent_key TEXT PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	latest_version TEXT NOT NULL DEFAULT '',
	install_hint TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS server_agents (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	binary TEXT NOT NULL,
	version TEXT NOT NULL DEFAULT '',
	path TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT 'cli',
	credential_mode TEXT NOT NULL DEFAULT 'env',
	provider_id TEXT NOT NULL DEFAULT '',
	sandbox_dir TEXT NOT NULL DEFAULT '',
	slots INTEGER NOT NULL DEFAULT 1,
	active_slots INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	archived_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS roles (
	id TEXT PRIMARY KEY,
	code TEXT UNIQUE NOT NULL,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	builtin INTEGER NOT NULL DEFAULT 0,
	data_scope TEXT NOT NULL DEFAULT 'all',
	menus_json TEXT NOT NULL DEFAULT '{}',
	projects_json TEXT NOT NULL DEFAULT '[]',
	archived_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS user_roles (
	user_id TEXT NOT NULL,
	role_id TEXT NOT NULL,
	granted_at TEXT NOT NULL,
	granted_by TEXT NOT NULL DEFAULT '',
	PRIMARY KEY(user_id, role_id)
);

CREATE TABLE IF NOT EXISTS resource_uids (
	type TEXT NOT NULL,
	id TEXT NOT NULL,
	uid TEXT NOT NULL,
	code TEXT NOT NULL DEFAULT '',
	handle TEXT NOT NULL DEFAULT '',
	scope TEXT NOT NULL DEFAULT '',
	parent_uid TEXT NOT NULL DEFAULT '',
	version TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	PRIMARY KEY(type, id),
	UNIQUE(uid),
	UNIQUE(type, scope, handle)
);

CREATE TABLE IF NOT EXISTS handle_aliases (
	type TEXT NOT NULL,
	scope TEXT NOT NULL,
	handle TEXT NOT NULL,
	uid TEXT NOT NULL,
	retired_at TEXT NOT NULL,
	PRIMARY KEY(type, scope, handle)
);

CREATE TABLE IF NOT EXISTS code_counters (
	type TEXT PRIMARY KEY,
	next INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS task_runs_task ON task_runs(task_id);
CREATE INDEX IF NOT EXISTS task_runs_started ON task_runs(started_at);
CREATE INDEX IF NOT EXISTS trace_events_task_seq ON trace_events(task_id,seq);
CREATE INDEX IF NOT EXISTS trace_events_run ON trace_events(run_id);
`
