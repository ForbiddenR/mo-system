CREATE TABLE public.instances (
    uid UUID PRIMARY KEY CONSTRAINT ck_instances_uid CHECK (uid <> '00000000-0000-0000-0000-000000000000'),
    namespace TEXT NOT NULL DEFAULT 'default' CONSTRAINT ck_instances_namespace CHECK (namespace ~ '[^[:space:]]'),
    name TEXT NOT NULL CONSTRAINT ck_instances_name CHECK (name ~ '[^[:space:]]'),
    labels JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_instances_labels CHECK (jsonb_typeof(labels) = 'object'),
    annotations JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_instances_annotations CHECK (jsonb_typeof(annotations) = 'object'),
    resource_version BIGINT NOT NULL DEFAULT 1 CONSTRAINT ck_instances_resource_version CHECK (resource_version > 0),
    generation BIGINT NOT NULL DEFAULT 1 CONSTRAINT ck_instances_generation CHECK (generation > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deletion_time TIMESTAMPTZ,

    runtime TEXT NOT NULL CONSTRAINT ck_instances_runtime CHECK (runtime IN ('kvm', 'firecracker', 'container', 'process')),
    desired_state TEXT NOT NULL CONSTRAINT ck_instances_desired_state CHECK (desired_state IN ('Running', 'Stopped')),
    image TEXT NOT NULL DEFAULT '' CONSTRAINT ck_instances_image CHECK (runtime = 'process' OR image ~ '[^[:space:]]'),
    restart_policy TEXT NOT NULL CONSTRAINT ck_instances_restart_policy CHECK (restart_policy IN ('Always', 'OnFailure', 'Never')),
    node_selector JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_instances_node_selector CHECK (jsonb_typeof(node_selector) = 'object'),
    runtime_config JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_instances_runtime_config CHECK (jsonb_typeof(runtime_config) = 'object'),

    request_cpu_milli BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_request_cpu_milli CHECK (request_cpu_milli >= 0),
    request_memory_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_request_memory_bytes CHECK (request_memory_bytes >= 0),
    request_disk_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_request_disk_bytes CHECK (request_disk_bytes >= 0),
    request_gpu BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_request_gpu CHECK (request_gpu >= 0),

    limit_cpu_milli BIGINT NOT NULL DEFAULT 0,
    limit_memory_bytes BIGINT NOT NULL DEFAULT 0,
    limit_disk_bytes BIGINT NOT NULL DEFAULT 0,
    limit_gpu BIGINT NOT NULL DEFAULT 0,

    usage_cpu_milli BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_usage_cpu_milli CHECK (usage_cpu_milli >= 0),
    usage_memory_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_usage_memory_bytes CHECK (usage_memory_bytes >= 0),
    usage_disk_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_usage_disk_bytes CHECK (usage_disk_bytes >= 0),
    usage_gpu BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_usage_gpu CHECK (usage_gpu >= 0),

    phase TEXT NOT NULL DEFAULT 'Pending',
    node_uid UUID,
    node_name TEXT,
    runtime_id TEXT,
    addresses JSONB NOT NULL DEFAULT '[]' CONSTRAINT ck_instances_addresses CHECK (jsonb_typeof(addresses) = 'array'),
    conditions JSONB NOT NULL DEFAULT '[]' CONSTRAINT ck_instances_conditions CHECK (jsonb_typeof(conditions) = 'array'),
    observed_generation BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_instances_observed_generation CHECK (observed_generation BETWEEN 0 AND generation),
    restart_count INTEGER NOT NULL DEFAULT 0 CONSTRAINT ck_instances_restart_count CHECK (restart_count >= 0),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    exit_code INTEGER,
    reason TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',

    CONSTRAINT ck_instances_phase CHECK (phase IN (
        'Pending', 'Scheduled', 'Creating', 'Starting', 'Running', 'Stopping',
        'Stopped', 'Succeeded', 'Failed', 'Deleting', 'Unknown'
    )),
    CONSTRAINT ck_instances_limit_cpu_milli CHECK (limit_cpu_milli = 0 OR limit_cpu_milli >= request_cpu_milli),
    CONSTRAINT ck_instances_limit_memory_bytes CHECK (limit_memory_bytes = 0 OR limit_memory_bytes >= request_memory_bytes),
    CONSTRAINT ck_instances_limit_disk_bytes CHECK (limit_disk_bytes = 0 OR limit_disk_bytes >= request_disk_bytes),
    CONSTRAINT ck_instances_limit_gpu CHECK (limit_gpu = 0 OR limit_gpu >= request_gpu),
    CONSTRAINT ck_instances_vm_memory CHECK (
        runtime NOT IN ('kvm', 'firecracker')
        OR (request_memory_bytes > 0 AND limit_memory_bytes = request_memory_bytes)
    ),
    CONSTRAINT ck_instances_binding CHECK (
        (node_uid IS NULL AND node_name IS NULL)
        OR (node_uid IS NOT NULL AND node_name IS NOT NULL AND node_name ~ '[^[:space:]]')
    ),
    CONSTRAINT fk_instances_nodes FOREIGN KEY (node_uid)
        REFERENCES public.nodes (uid) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX uk_instances_namespace_name ON public.instances (namespace, name);
CREATE INDEX idx_instances_node_uid ON public.instances (node_uid);
CREATE INDEX idx_instances_phase ON public.instances (phase);
CREATE INDEX idx_instances_schedulable ON public.instances (created_at, uid)
    WHERE desired_state = 'Running' AND node_uid IS NULL AND deletion_time IS NULL;
CREATE INDEX idx_instances_labels ON public.instances USING GIN (labels);

COMMENT ON TABLE public.instances IS '实例期望配置、当前节点绑定和运行状态';
COMMENT ON COLUMN public.instances.uid IS '由 Go 生成的实例 UUID v7';
COMMENT ON COLUMN public.instances.namespace IS '实例所属命名空间';
COMMENT ON COLUMN public.instances.name IS '命名空间内唯一的实例名称';
COMMENT ON COLUMN public.instances.labels IS '实例标签';
COMMENT ON COLUMN public.instances.annotations IS '实例注解';
COMMENT ON COLUMN public.instances.resource_version IS '乐观锁版本';
COMMENT ON COLUMN public.instances.generation IS '实例配置版本';
COMMENT ON COLUMN public.instances.created_at IS '创建时间';
COMMENT ON COLUMN public.instances.updated_at IS '最后更新时间';
COMMENT ON COLUMN public.instances.deletion_time IS '请求删除时间';
COMMENT ON COLUMN public.instances.runtime IS '运行时类型';
COMMENT ON COLUMN public.instances.desired_state IS '期望运行状态';
COMMENT ON COLUMN public.instances.image IS '镜像引用';
COMMENT ON COLUMN public.instances.restart_policy IS '重启策略';
COMMENT ON COLUMN public.instances.node_selector IS '节点标签选择器';
COMMENT ON COLUMN public.instances.runtime_config IS '运行时专属配置';
COMMENT ON COLUMN public.instances.request_cpu_milli IS 'CPU（毫核）请求量';
COMMENT ON COLUMN public.instances.request_memory_bytes IS '内存（字节）请求量';
COMMENT ON COLUMN public.instances.request_disk_bytes IS '磁盘（字节）请求量';
COMMENT ON COLUMN public.instances.request_gpu IS 'GPU（个）请求量';
COMMENT ON COLUMN public.instances.limit_cpu_milli IS 'CPU（毫核）上限，0 表示未设置';
COMMENT ON COLUMN public.instances.limit_memory_bytes IS '内存（字节）上限，0 表示未设置';
COMMENT ON COLUMN public.instances.limit_disk_bytes IS '磁盘（字节）上限，0 表示未设置';
COMMENT ON COLUMN public.instances.limit_gpu IS 'GPU（个）上限，0 表示未设置';
COMMENT ON COLUMN public.instances.usage_cpu_milli IS 'CPU（毫核）实测用量';
COMMENT ON COLUMN public.instances.usage_memory_bytes IS '内存（字节）实测用量';
COMMENT ON COLUMN public.instances.usage_disk_bytes IS '磁盘（字节）实测用量';
COMMENT ON COLUMN public.instances.usage_gpu IS 'GPU（个）实测用量';
COMMENT ON COLUMN public.instances.phase IS '实例当前阶段';
COMMENT ON COLUMN public.instances.node_uid IS '当前绑定的节点 UID';
COMMENT ON COLUMN public.instances.node_name IS '当前绑定的节点名称';
COMMENT ON COLUMN public.instances.runtime_id IS '运行时分配的实例标识';
COMMENT ON COLUMN public.instances.addresses IS '网络地址列表';
COMMENT ON COLUMN public.instances.conditions IS '实例状况列表';
COMMENT ON COLUMN public.instances.observed_generation IS 'Agent 已处理的配置版本';
COMMENT ON COLUMN public.instances.restart_count IS '重启次数';
COMMENT ON COLUMN public.instances.started_at IS '启动时间';
COMMENT ON COLUMN public.instances.finished_at IS '结束时间';
COMMENT ON COLUMN public.instances.exit_code IS '退出码，空值表示尚未上报';
COMMENT ON COLUMN public.instances.reason IS '状态原因';
COMMENT ON COLUMN public.instances.message IS '状态说明';

---- create above / drop below ----
DROP TABLE public.instances;
