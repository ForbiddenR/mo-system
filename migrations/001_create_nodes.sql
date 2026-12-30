CREATE TABLE public.nodes (
    uid UUID PRIMARY KEY CONSTRAINT ck_nodes_uid CHECK (uid <> '00000000-0000-0000-0000-000000000000'),
    name TEXT NOT NULL CONSTRAINT ck_nodes_name CHECK (name ~ '[^[:space:]]'),
    labels JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_nodes_labels CHECK (jsonb_typeof(labels) = 'object'),
    annotations JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_nodes_annotations CHECK (jsonb_typeof(annotations) = 'object'),
    resource_version BIGINT NOT NULL DEFAULT 1 CONSTRAINT ck_nodes_resource_version CHECK (resource_version > 0),
    generation BIGINT NOT NULL DEFAULT 1 CONSTRAINT ck_nodes_generation CHECK (generation > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deletion_time TIMESTAMPTZ,

    unschedulable BOOLEAN NOT NULL DEFAULT FALSE,
    phase TEXT NOT NULL DEFAULT 'Pending' CONSTRAINT ck_nodes_phase CHECK (phase IN ('Pending', 'Ready', 'NotReady', 'Unknown')),
    last_heartbeat_time TIMESTAMPTZ,
    node_info JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_nodes_node_info CHECK (jsonb_typeof(node_info) = 'object'),
    addresses JSONB NOT NULL DEFAULT '[]' CONSTRAINT ck_nodes_addresses CHECK (jsonb_typeof(addresses) = 'array'),
    runtimes JSONB NOT NULL DEFAULT '[]' CONSTRAINT ck_nodes_runtimes CHECK (jsonb_typeof(runtimes) = 'array'),
    conditions JSONB NOT NULL DEFAULT '[]' CONSTRAINT ck_nodes_conditions CHECK (jsonb_typeof(conditions) = 'array'),

    capacity_cpu_milli BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_capacity_cpu_milli CHECK (capacity_cpu_milli >= 0),
    capacity_memory_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_capacity_memory_bytes CHECK (capacity_memory_bytes >= 0),
    capacity_disk_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_capacity_disk_bytes CHECK (capacity_disk_bytes >= 0),
    capacity_gpu BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_capacity_gpu CHECK (capacity_gpu >= 0),

    reserved_cpu_milli BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_reserved_cpu_milli CHECK (reserved_cpu_milli >= 0),
    reserved_memory_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_reserved_memory_bytes CHECK (reserved_memory_bytes >= 0),
    reserved_disk_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_reserved_disk_bytes CHECK (reserved_disk_bytes >= 0),
    reserved_gpu BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_reserved_gpu CHECK (reserved_gpu >= 0),

    usage_cpu_milli BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_usage_cpu_milli CHECK (usage_cpu_milli >= 0),
    usage_memory_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_usage_memory_bytes CHECK (usage_memory_bytes >= 0),
    usage_disk_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_usage_disk_bytes CHECK (usage_disk_bytes >= 0),
    usage_gpu BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_nodes_usage_gpu CHECK (usage_gpu >= 0),

    allocatable_cpu_milli BIGINT GENERATED ALWAYS AS (GREATEST(capacity_cpu_milli - reserved_cpu_milli, 0)) STORED,
    allocatable_memory_bytes BIGINT GENERATED ALWAYS AS (GREATEST(capacity_memory_bytes - reserved_memory_bytes, 0)) STORED,
    allocatable_disk_bytes BIGINT GENERATED ALWAYS AS (GREATEST(capacity_disk_bytes - reserved_disk_bytes, 0)) STORED,
    allocatable_gpu BIGINT GENERATED ALWAYS AS (GREATEST(capacity_gpu - reserved_gpu, 0)) STORED
);

CREATE UNIQUE INDEX uk_nodes_name ON public.nodes (name);
CREATE INDEX idx_nodes_schedulable ON public.nodes (uid)
    WHERE phase = 'Ready' AND unschedulable = FALSE AND deletion_time IS NULL;
CREATE INDEX idx_nodes_last_heartbeat_time ON public.nodes (last_heartbeat_time)
    WHERE deletion_time IS NULL;
CREATE INDEX idx_nodes_labels ON public.nodes USING GIN (labels);

COMMENT ON TABLE public.nodes IS '集群计算节点及其资源与健康状态';
COMMENT ON COLUMN public.nodes.uid IS '由 Go 生成的节点 UUID v7';
COMMENT ON COLUMN public.nodes.name IS '集群内唯一的节点名称';
COMMENT ON COLUMN public.nodes.labels IS '调度筛选标签';
COMMENT ON COLUMN public.nodes.annotations IS '附加注解';
COMMENT ON COLUMN public.nodes.resource_version IS '乐观锁版本';
COMMENT ON COLUMN public.nodes.generation IS '节点配置版本';
COMMENT ON COLUMN public.nodes.created_at IS '创建时间';
COMMENT ON COLUMN public.nodes.updated_at IS '最后更新时间';
COMMENT ON COLUMN public.nodes.deletion_time IS '请求删除的时间';
COMMENT ON COLUMN public.nodes.unschedulable IS '是否禁止调度新实例';
COMMENT ON COLUMN public.nodes.phase IS '节点阶段';
COMMENT ON COLUMN public.nodes.last_heartbeat_time IS '最近一次心跳时间';
COMMENT ON COLUMN public.nodes.node_info IS '宿主机系统信息';
COMMENT ON COLUMN public.nodes.addresses IS '节点地址列表';
COMMENT ON COLUMN public.nodes.runtimes IS '运行时能力列表';
COMMENT ON COLUMN public.nodes.conditions IS '节点健康状况列表';
COMMENT ON COLUMN public.nodes.capacity_cpu_milli IS '总容量，CPU（毫核）';
COMMENT ON COLUMN public.nodes.capacity_memory_bytes IS '总容量，内存（字节）';
COMMENT ON COLUMN public.nodes.capacity_disk_bytes IS '总容量，磁盘（字节）';
COMMENT ON COLUMN public.nodes.capacity_gpu IS '总容量，GPU（个）';
COMMENT ON COLUMN public.nodes.reserved_cpu_milli IS '宿主机预留量，CPU（毫核）';
COMMENT ON COLUMN public.nodes.reserved_memory_bytes IS '宿主机预留量，内存（字节）';
COMMENT ON COLUMN public.nodes.reserved_disk_bytes IS '宿主机预留量，磁盘（字节）';
COMMENT ON COLUMN public.nodes.reserved_gpu IS '宿主机预留量，GPU（个）';
COMMENT ON COLUMN public.nodes.usage_cpu_milli IS '实测用量，CPU（毫核）';
COMMENT ON COLUMN public.nodes.usage_memory_bytes IS '实测用量，内存（字节）';
COMMENT ON COLUMN public.nodes.usage_disk_bytes IS '实测用量，磁盘（字节）';
COMMENT ON COLUMN public.nodes.usage_gpu IS '实测用量，GPU（个）';
COMMENT ON COLUMN public.nodes.allocatable_cpu_milli IS '可分配总量，CPU（毫核）';
COMMENT ON COLUMN public.nodes.allocatable_memory_bytes IS '可分配总量，内存（字节）';
COMMENT ON COLUMN public.nodes.allocatable_disk_bytes IS '可分配总量，磁盘（字节）';
COMMENT ON COLUMN public.nodes.allocatable_gpu IS '可分配总量，GPU（个）';

---- create above / drop below ----
DROP TABLE public.nodes;
