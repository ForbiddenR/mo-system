CREATE TABLE public.allocations (
    uid UUID PRIMARY KEY CONSTRAINT ck_allocations_uid CHECK (uid <> '00000000-0000-0000-0000-000000000000'),
    namespace TEXT NOT NULL CONSTRAINT ck_allocations_namespace CHECK (namespace ~ '[^[:space:]]'),
    name TEXT NOT NULL CONSTRAINT ck_allocations_name CHECK (name ~ '[^[:space:]]'),
    labels JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_allocations_labels CHECK (jsonb_typeof(labels) = 'object'),
    annotations JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_allocations_annotations CHECK (jsonb_typeof(annotations) = 'object'),
    resource_version BIGINT NOT NULL DEFAULT 1 CONSTRAINT ck_allocations_resource_version CHECK (resource_version > 0),
    generation BIGINT NOT NULL DEFAULT 1 CONSTRAINT ck_allocations_generation CHECK (generation > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deletion_time TIMESTAMPTZ,

    instance_uid UUID NOT NULL CONSTRAINT ck_allocations_instance_uid CHECK (instance_uid <> '00000000-0000-0000-0000-000000000000'),
    instance_name TEXT NOT NULL CONSTRAINT ck_allocations_instance_name CHECK (instance_name ~ '[^[:space:]]'),
    instance_generation BIGINT NOT NULL CONSTRAINT ck_allocations_instance_generation CHECK (instance_generation > 0),
    node_uid UUID NOT NULL CONSTRAINT ck_allocations_node_uid CHECK (node_uid <> '00000000-0000-0000-0000-000000000000'),
    node_name TEXT NOT NULL CONSTRAINT ck_allocations_node_name CHECK (node_name ~ '[^[:space:]]'),

    cpu_milli BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_allocations_cpu_milli CHECK (cpu_milli >= 0),
    memory_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_allocations_memory_bytes CHECK (memory_bytes >= 0),
    disk_bytes BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_allocations_disk_bytes CHECK (disk_bytes >= 0),
    gpu BIGINT NOT NULL DEFAULT 0 CONSTRAINT ck_allocations_gpu CHECK (gpu >= 0),

    phase TEXT NOT NULL DEFAULT 'Reserved' CONSTRAINT ck_allocations_phase CHECK (phase IN ('Reserved', 'Bound', 'Releasing', 'Released')),
    reserved_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    bound_at TIMESTAMPTZ,
    released_at TIMESTAMPTZ,
    reason TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',

    CONSTRAINT ck_allocations_binding CHECK (
        (phase <> 'Reserved' OR bound_at IS NULL)
        AND (phase <> 'Bound' OR bound_at IS NOT NULL)
    ),
    CONSTRAINT ck_allocations_release CHECK ((phase = 'Released') = (released_at IS NOT NULL)),
    CONSTRAINT ck_allocations_time_order CHECK (
        (bound_at IS NULL OR bound_at >= reserved_at)
        AND (released_at IS NULL OR released_at >= COALESCE(bound_at, reserved_at))
    )
);

CREATE UNIQUE INDEX uk_allocations_namespace_name ON public.allocations (namespace, name);
CREATE UNIQUE INDEX uk_allocations_active_instance ON public.allocations (instance_uid)
    WHERE phase IN ('Reserved', 'Bound', 'Releasing');
CREATE INDEX idx_allocations_active_node ON public.allocations (node_uid)
    WHERE phase IN ('Reserved', 'Bound', 'Releasing');
CREATE INDEX idx_allocations_instance_history ON public.allocations (instance_uid, reserved_at DESC, uid DESC);
CREATE INDEX idx_allocations_node_history ON public.allocations (node_uid, reserved_at DESC, uid DESC);

COMMENT ON TABLE public.allocations IS '实例在节点上的资源分配记录，释放后保留历史';
COMMENT ON COLUMN public.allocations.uid IS '由 Go 生成的分配记录 UUID v7';
COMMENT ON COLUMN public.allocations.namespace IS '实例所属命名空间快照';
COMMENT ON COLUMN public.allocations.name IS '命名空间内唯一的分配记录名称';
COMMENT ON COLUMN public.allocations.labels IS '分配记录标签';
COMMENT ON COLUMN public.allocations.annotations IS '分配记录注解';
COMMENT ON COLUMN public.allocations.resource_version IS '乐观锁版本';
COMMENT ON COLUMN public.allocations.generation IS '分配配置版本';
COMMENT ON COLUMN public.allocations.created_at IS '创建时间';
COMMENT ON COLUMN public.allocations.updated_at IS '最后更新时间';
COMMENT ON COLUMN public.allocations.deletion_time IS '请求删除时间，标记删除不会释放资源';
COMMENT ON COLUMN public.allocations.instance_uid IS '所属实例 UID';
COMMENT ON COLUMN public.allocations.instance_name IS '实例名称快照';
COMMENT ON COLUMN public.allocations.instance_generation IS '分配对应的实例配置版本';
COMMENT ON COLUMN public.allocations.node_uid IS '预留资源的节点 UID';
COMMENT ON COLUMN public.allocations.node_name IS '节点名称快照';
COMMENT ON COLUMN public.allocations.cpu_milli IS '预留 CPU（毫核）';
COMMENT ON COLUMN public.allocations.memory_bytes IS '预留内存（字节）';
COMMENT ON COLUMN public.allocations.disk_bytes IS '预留磁盘（字节）';
COMMENT ON COLUMN public.allocations.gpu IS '预留 GPU（个）';
COMMENT ON COLUMN public.allocations.phase IS '分配阶段，仅 Released 不计入占用';
COMMENT ON COLUMN public.allocations.reserved_at IS '资源预留时间';
COMMENT ON COLUMN public.allocations.bound_at IS '绑定时间，未完成绑定时为空';
COMMENT ON COLUMN public.allocations.released_at IS '确认完全释放资源的时间';
COMMENT ON COLUMN public.allocations.reason IS '状态原因';
COMMENT ON COLUMN public.allocations.message IS '状态说明';

---- create above / drop below ----
DROP TABLE public.allocations;
