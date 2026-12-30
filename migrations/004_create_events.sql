CREATE TABLE public.events (
    uid UUID PRIMARY KEY CONSTRAINT ck_events_uid CHECK (uid <> '00000000-0000-0000-0000-000000000000'),
    namespace TEXT NOT NULL DEFAULT '' CONSTRAINT ck_events_namespace CHECK (namespace = '' OR namespace ~ '[^[:space:]]'),
    name TEXT NOT NULL CONSTRAINT ck_events_name CHECK (name ~ '[^[:space:]]'),
    labels JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_events_labels CHECK (jsonb_typeof(labels) = 'object'),
    annotations JSONB NOT NULL DEFAULT '{}' CONSTRAINT ck_events_annotations CHECK (jsonb_typeof(annotations) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    type TEXT NOT NULL CONSTRAINT ck_events_type CHECK (type IN ('Normal', 'Warning', 'Error')),
    reason TEXT NOT NULL CONSTRAINT ck_events_reason CHECK (reason ~ '[^[:space:]]'),
    message TEXT NOT NULL CONSTRAINT ck_events_message CHECK (message ~ '[^[:space:]]'),
    event_time TIMESTAMPTZ NOT NULL,
    source_component TEXT NOT NULL,
    source_host TEXT NOT NULL DEFAULT '',

    regarding_api_version TEXT NOT NULL CONSTRAINT ck_events_regarding_api_version CHECK (regarding_api_version ~ '[^[:space:]]'),
    regarding_kind TEXT NOT NULL CONSTRAINT ck_events_regarding_kind CHECK (regarding_kind ~ '[^[:space:]]'),
    regarding_uid UUID NOT NULL CONSTRAINT ck_events_regarding_uid CHECK (regarding_uid <> '00000000-0000-0000-0000-000000000000'),
    regarding_name TEXT NOT NULL CONSTRAINT ck_events_regarding_name CHECK (regarding_name ~ '[^[:space:]]'),
    regarding_namespace TEXT NOT NULL DEFAULT '' CONSTRAINT ck_events_regarding_namespace CHECK (regarding_namespace = namespace),

    related_api_version TEXT CONSTRAINT ck_events_related_api_version CHECK (related_api_version ~ '[^[:space:]]'),
    related_kind TEXT CONSTRAINT ck_events_related_kind CHECK (related_kind ~ '[^[:space:]]'),
    related_uid UUID CONSTRAINT ck_events_related_uid CHECK (related_uid <> '00000000-0000-0000-0000-000000000000'),
    related_name TEXT CONSTRAINT ck_events_related_name CHECK (related_name ~ '[^[:space:]]'),
    related_namespace TEXT CONSTRAINT ck_events_related_namespace CHECK (related_namespace = '' OR related_namespace ~ '[^[:space:]]'),

    CONSTRAINT ck_events_source_component CHECK (
        source_component IN ('apiserver', 'scheduler', 'controller', 'agent', 'runtime')
    ),
    CONSTRAINT ck_events_related CHECK (
        num_nonnulls(related_api_version, related_kind, related_uid, related_name, related_namespace) IN (0, 5)
    )
);

CREATE INDEX idx_events_event_time ON public.events (event_time DESC, uid DESC);
CREATE INDEX idx_events_namespace ON public.events (namespace, event_time DESC, uid DESC);
CREATE INDEX idx_events_regarding ON public.events (regarding_uid, event_time DESC, uid DESC);
CREATE INDEX idx_events_related ON public.events (related_uid, event_time DESC, uid DESC)
    WHERE related_uid IS NOT NULL;
CREATE INDEX idx_events_created_at ON public.events (created_at);

COMMENT ON TABLE public.events IS '资源生命周期事件及关联对象快照';
COMMENT ON COLUMN public.events.uid IS '事件 UUID v7，重试时复用';
COMMENT ON COLUMN public.events.namespace IS '主要关联对象的命名空间，集群级资源使用空字符串';
COMMENT ON COLUMN public.events.name IS '事件名称，允许重复';
COMMENT ON COLUMN public.events.labels IS '事件标签';
COMMENT ON COLUMN public.events.annotations IS '事件注解';
COMMENT ON COLUMN public.events.created_at IS '事件入库时间';
COMMENT ON COLUMN public.events.type IS '事件级别';
COMMENT ON COLUMN public.events.reason IS '可扩展的事件原因标识';
COMMENT ON COLUMN public.events.message IS '事件描述，禁止包含敏感信息';
COMMENT ON COLUMN public.events.event_time IS '来源组件观察到事件的时间';
COMMENT ON COLUMN public.events.source_component IS '事件来源组件';
COMMENT ON COLUMN public.events.source_host IS '事件来源主机';
COMMENT ON COLUMN public.events.regarding_api_version IS '主要关联对象的API 版本';
COMMENT ON COLUMN public.events.regarding_kind IS '主要关联对象的类型';
COMMENT ON COLUMN public.events.regarding_uid IS '主要关联对象的UID';
COMMENT ON COLUMN public.events.regarding_name IS '主要关联对象的名称';
COMMENT ON COLUMN public.events.regarding_namespace IS '主要关联对象的命名空间';
COMMENT ON COLUMN public.events.related_api_version IS '次要关联对象的API 版本';
COMMENT ON COLUMN public.events.related_kind IS '次要关联对象的类型';
COMMENT ON COLUMN public.events.related_uid IS '次要关联对象的UID';
COMMENT ON COLUMN public.events.related_name IS '次要关联对象的名称';
COMMENT ON COLUMN public.events.related_namespace IS '次要关联对象的命名空间';

---- create above / drop below ----
DROP TABLE public.events;
