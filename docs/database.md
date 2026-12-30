# PostgreSQL 持久化设计

本规范适用于 [系统设计](design.md#存储与并发) 中的四类核心资源。字段语义以 [api/v1](../api/v1/) 中的 Go 模型为准。本文记录映射和约束，具体 DDL 由迁移脚本维护。下文 SQL 仅用于说明并发和唯一性规则。

## 表与作用域

使用 PostgreSQL 默认的 `public` schema。业务表以 `uid` 为主键，Go 使用标准库 `uuid.NewV7()` 生成标识。名称用于展示和查询，跨资源关联以 UID 为准，避免删除后重用名称导致历史记录指向新对象。

| 表 | 模型 | 作用域及唯一性 |
| --- | --- | --- |
| `nodes` | [Node](../api/v1/node.go) | 集群级，`name` 全局唯一，无 `namespace` 列 |
| `instances` | [Instance](../api/v1/instance.go) | 命名空间级，`(namespace, name)` 唯一 |
| `allocations` | [Allocation](../api/v1/allocation.go) | 继承实例命名空间，每个实例最多一条有效记录，可保留多条历史记录 |
| `events` | [Event](../api/v1/event.go) | 跟随主要关联对象，集群级事件的命名空间为空。按事件 UID 去重，允许名称重复 |
| `schema_migrations` | 迁移版本记录 | 由 tern/v2 管理，单行 version 列记录当前版本 |

表名用复数，表名和列名使用小写蛇形命名。引用列按目标命名，如 `node_uid`。索引和约束采用以下规则。

| 对象 | 格式 | 示例 |
| --- | --- | --- |
| 普通索引 | `idx_<表>_<字段>` | `idx_instances_phase` |
| 唯一索引 | `uk_<表>_<字段或用途>` | `uk_allocations_active_instance` |
| 外键 | `fk_<表>_<目标表>` | `fk_instances_nodes` |
| 检查约束 | `ck_<表>_<规则>` | `ck_nodes_phase` |

## Go 与 PostgreSQL 类型

| Go 类型 | PostgreSQL 类型 | 约定 |
| --- | --- | --- |
| `uuid.UUID`、`*uuid.UUID` | `UUID` | 可选引用使用 SQL NULL，禁止用全零 UUID 代替未绑定 |
| `string`、`bool` | `TEXT`、`BOOLEAN` | 必填名称等非空字段同时检查空白字符串 |
| `int32`、`*int32` | `INTEGER` | 退出码 0 表示成功，NULL 表示尚未上报 |
| `int64` | `BIGINT` | 资源数量、配置版本和乐观锁版本 |
| `time.Time`、`*time.Time` | `TIMESTAMPTZ` | Go 统一读写 UTC，可选时间使用 NULL |
| `map[string]string` | `JSONB` | 标签、注解和节点选择器使用 JSON 对象 |
| 独立的 `[]string` 列 | `TEXT[]` | 运行时配置内部的字符串列表随 JSONB 一起保存 |
| 结构体和结构体列表 | `JSONB` | 用于嵌套配置、地址、条件和运行时能力 |
| 有限枚举 | `TEXT` 加 `CHECK` | 约束取值与 Go 常量一致，可扩展的 `EventReason` 仅要求非空 |

数据库时间精度为微秒。写入前统一到微秒精度，往返测试使用同一精度比较。Repository 集成测试需覆盖 Go 标准库 UUID 与 pgx/v5 的双向转换、可空引用和 UTC 时间。数据库专用类型保留在持久化层。

## 公共元数据

[ObjectMeta](../api/v1/metadata.go) 的通用映射如下。除注明可空或按表省略的字段外，列均为 `NOT NULL`。

| Go 字段 | 列名 | 类型及初始值 |
| --- | --- | --- |
| UID | `uid` | `UUID PRIMARY KEY`，由 Go 生成 |
| Name | `name` | `TEXT`，必填 |
| Namespace | `namespace` | `TEXT`，实例默认 `default`，其他表遵循作用域规则 |
| Labels、Annotations | `labels`、`annotations` | `JSONB`，默认 `'{}'::jsonb` |
| ResourceVersion | `resource_version` | `BIGINT`，初始值 1 |
| Generation | `generation` | `BIGINT`，初始值 1 |
| CreatedAt、UpdatedAt | `created_at`、`updated_at` | `TIMESTAMPTZ`，默认 `now()` |
| DeletionTime | `deletion_time` | `TIMESTAMPTZ`，默认 NULL |

Repository 根据所属表还原资源顶层的 `apiVersion` 和 `kind`。事件引用可能指向不同类型的对象，因此单独保留引用对象的版本和类型。事件只追加，允许省略更新版本和删除标记等不适用字段。

## 资源字段与账目

对可筛选、聚合和约束的数值使用独立列。每组 [ResourceList](../api/v1/resource.go) 展开为四个 `BIGINT` 字段，普通资源列默认 0，持久化值不得为负数。

| Go 字段 | 列名后缀 | 单位 |
| --- | --- | --- |
| CPUMilli | `cpu_milli` | 毫核，1000 表示一个逻辑 CPU 的计算时间 |
| MemoryBytes | `memory_bytes` | 字节 |
| DiskBytes | `disk_bytes` | 字节 |
| GPU | `gpu` | 整数设备数量 |

| 表 | 字段组 | 示例 |
| --- | --- | --- |
| `nodes` | `capacity_`、`reserved_`、`allocatable_`、`usage_` | `reserved_memory_bytes` |
| `instances` | `request_`、`limit_`、`usage_` | `request_cpu_milli` |
| `allocations` | 无前缀 | `disk_bytes` |

资源上限为 0 表示未显式设置上限。非零上限必须大于或等于请求量。首期 KVM 和 Firecracker 要求内存请求为正且等于内存上限。虚拟机的 vCPU 数量由运行时配置单独描述。

**有效 Allocation 是分配账目的唯一依据。** 同一节点的 `Reserved`、`Bound`、`Releasing` 都计入占用。只有 `Released` 排除在汇总之外。未知状态或汇总溢出时停止本次分配并返回错误。

- `Allocatable = max(Capacity - Reserved, 0)`。节点的四个 `allocatable_*` 字段均为存储生成列。宿主机容量降至预留量以下时仍可上报真实容量，对应的可分配总量归零。
- `Allocated = SUM(有效分配记录的资源量)`。按 `node_uid` 筛选。空集合按 0 处理，PostgreSQL 的 `SUM(BIGINT)` 返回 `NUMERIC`，转换到 Go 的 `int64` 前要检查范围。
- `Available = Allocatable - Allocated`。差值可以为负，表示资源缺口。节点表不持久化 Allocated 或 Available。Usage 只表示实测用量。

确认实例已停机后，若仍占用本地磁盘，保留 Bound 记录并将已释放的资源数值归零。节点失联时保留原分配。扩容先预留增量，缩容等运行时确认后再减少账目。

## 各表的其他字段

| 表 | 独立列 | 嵌套数据 |
| --- | --- | --- |
| `nodes` | `phase`、`unschedulable`、`last_heartbeat_time` | `node_info`、`addresses`、`runtimes`、`conditions` 使用 JSONB |
| `instances` | `runtime`、`desired_state`、`restart_policy`、`image`、`phase`、`node_uid`、`node_name`、`runtime_id`、`observed_generation`、`restart_count`、`started_at`、`finished_at`、`exit_code`、`reason`、`message` | `node_selector`、`runtime_config`、`addresses`、`conditions` 使用 JSONB |
| `allocations` | `instance_uid`、`instance_name`、`instance_generation`、`node_uid`、`node_name`、`phase`、`reserved_at`、`bound_at`、`released_at`、`reason`、`message` | 实例配置版本与分配记录自身的 generation 分开保存 |
| `events` | `type`、`reason`、`message`、`event_time`、`source_component`、`source_host`、`regarding_uid`、`related_uid` | 保存主、次资源引用快照，包含版本、类型、名称和命名空间。次引用可空 |

按 `runtime` 将 `runtime_config` 解码为对应的 VM、Container 或 Process 配置。KVM 和 Firecracker 使用 VM 配置。事件发生时间 `event_time` 与入库时间 `created_at` 分开记录，事件查询按 `event_time` 和 `uid` 稳定排序。

### 节点表

[迁移 001](../migrations/001_create_nodes.sql) 创建 `public.nodes`。新节点默认处于 `Pending`，允许的其他阶段为 `Ready`、`NotReady` 和 `Unknown`。`unschedulable` 默认为 false，首次心跳前 `last_heartbeat_time` 为空。数据库检查 JSONB 顶层类型，标签、注解和系统信息默认为空对象，地址、运行时和条件默认为空数组。

除 UID 主键外，节点表有四个索引。

| 索引 | 用途 |
| --- | --- |
| `uk_nodes_name` | 保证节点名称唯一，包括正在删除的节点 |
| `idx_nodes_schedulable` | 按 UID 索引处于 Ready、未禁止调度且未标记删除的节点。调度时还需检查健康条件、运行时和剩余资源 |
| `idx_nodes_last_heartbeat_time` | 按心跳时间筛选未标记删除的节点 |
| `idx_nodes_labels` | 使用 GIN 支持标签包含查询，如 `labels @> '{"region":"cn"}'::jsonb`，也支持键存在查询 |

回滚至版本 0 会删除节点表及其数据。

### 节点更新

[NodeRepository](../internal/repository/node.go) 的四个更新方法均要求 Context 携带事务。先锁定节点，再检查调用方传入的 `resource_version`，最后比较字段。即使内容相同，旧版本也返回 `ErrConflict`。版本匹配且值未变化时不写入，版本号和更新时间保持不变。

| 方法 | 写入范围 | 特殊规则 |
| --- | --- | --- |
| `UpdateSpec` | 禁止调度标志和宿主机预留资源 | 仅此方法递增 `generation`，可分配量由数据库重算 |
| `UpdateStatus` | 阶段、地址、系统信息、运行时、条件、容量、实测用量 | 忽略上报的心跳、可分配量和已分配量，条件时间按 UTC 微秒精度比较 |
| `UpdateMetadata` | 标签和注解 | 两个集合整体替换，nil 清空对应字段 |
| `UpdateHeartbeat` | 最近心跳时间 | 仅锁定读取版本及心跳，首次写入或时间推进才更新，不查询分配账目 |

实际写入都会递增 `resource_version` 并更新 `updated_at`。心跳和其他更新共用版本号。前三个方法返回完整节点，心跳仅返回错误。

### 实例表

[迁移 002](../migrations/002_create_instances.sql) 创建 `public.instances`。实例名在命名空间内唯一，标记删除后仍占用名称。新实例默认为 `Pending`，`observed_generation` 从 0 开始且不能超过 `generation`。运行时、期望状态和重启策略由调用方显式提供。除 process 外均要求非空镜像引用。数据库校验 JSONB 顶层类型，运行时配置内部字段由 Go 模型校验。

`node_uid` 与 `node_name` 只表示当前绑定，未绑定时均为 NULL。绑定时两者必须同时写入，`node_uid` 外键禁止物理删除仍有绑定的节点。绑定事务从锁定的节点读取名称，确保 UID 和名称一致。实例解绑时同时清空两列。

一次资源分配对应一条 Allocation，直接关联实例和节点。分配阶段变化更新同一条记录。释放后再次分配会创建新记录，即使回到同一节点。更新实例标签或上报运行状态不会创建分配记录。

除 UID 主键外，实例表有五个索引。

| 索引 | 用途 |
| --- | --- |
| `uk_instances_namespace_name` | 保证命名空间内名称唯一 |
| `idx_instances_node_uid` | 查询指定节点当前绑定的实例 |
| `idx_instances_phase` | 按实际阶段筛选实例 |
| `idx_instances_schedulable` | 按创建时间和 UID 查询期望运行、尚未绑定且未标记删除的实例 |
| `idx_instances_labels` | 使用 GIN 筛选实例标签 |

回滚至版本 1 会删除实例表及其数据，保留节点表。

### 资源分配表

[迁移 003](../migrations/003_create_allocations.sql) 创建 `public.allocations`。每次分配使用新的 UID，名称在实例所属命名空间内唯一，已释放记录仍占用原名称。`instance_generation` 表示分配对应的实例配置版本，`generation` 表示分配自身的配置版本。

| 阶段 | 时间约束 | 计入节点占用 |
| --- | --- | --- |
| Reserved | 默认阶段，记录预留时间，尚未绑定 | 是 |
| Bound | 必须记录绑定时间 | 是 |
| Releasing | 保留已有绑定时间，未完成绑定时可为空 | 是 |
| Released | 必须记录释放时间，保留已有绑定时间 | 否 |

所有记录均有 `reserved_at`。只有 Released 可以填写 `released_at`。绑定时间不得早于预留时间，释放时间不得早于预留时间和已有的绑定时间。标记删除不会释放资源。数据库检查单行状态和时间，后续 Service 负责限制状态流转，禁止重新激活 Released 记录。

`instance_uid` 和 `node_uid` 直接标识分配涉及的实例和节点。两列不建外键，以便物理删除后仍能按原 UID 查询名称、命名空间和分配历史。后续分配事务须锁定并核实实例和节点，删除事务须检查有效分配。直接写入数据库可能产生孤立记录。

除 UID 主键外，分配表有五个索引。

| 索引 | 用途 |
| --- | --- |
| `uk_allocations_namespace_name` | 保证命名空间内分配名称唯一 |
| `uk_allocations_active_instance` | 限制同一实例最多一条有效分配 |
| `idx_allocations_active_node` | 按节点汇总有效分配 |
| `idx_allocations_instance_history` | 按实例查询全部分配，按预留时间和 UID 倒序排列 |
| `idx_allocations_node_history` | 按节点查询全部分配，排序同上 |

回滚至版本 2 会删除分配表及全部分配账目，保留实例表和节点表。

### 事件表

[迁移 004](../migrations/004_create_events.sql) 创建 `public.events`。事件名称可以重复。产生事件的组件生成 UUID v7，重试时复用同一个 UID。写入方使用 `INSERT ... ON CONFLICT (uid) DO NOTHING`，保留首次写入的内容。事件不设 `resource_version`、`generation`、`updated_at` 和 `deletion_time`。只追加由应用写入路径保证，迁移不设置阻止直接更新的触发器。

- `type` 支持 Normal、Warning、Error。`source_component` 支持 apiserver、scheduler、controller、agent、runtime。未指定来源主机时 `source_host` 为空字符串。
- `reason` 是可扩展的原因标识，和 `message` 一样必须包含非空白字符。来源组件应在发送前移除密码、令牌等敏感信息。
- `regarding_*` 保存主要对象的 API 版本、类型、UID、名称和命名空间。事件的 `namespace` 必须与 `regarding_namespace` 相同。集群级对象使用空字符串表示命名空间。
- `related_*` 保存次要对象的同类信息。没有次要对象时五列全部为 NULL。关联节点时五列都要填写，其中 `related_namespace` 为空字符串。两组引用均不建外键，资源删除后仍保留快照。

除 UID 主键外，事件表有五个索引。列表查询按 `event_time DESC, uid DESC` 排序，补报事件按来源组件观察到的时间归位。查询某个资源的所有关联事件时使用 `regarding_uid = $1 OR related_uid = $1`。

| 索引 | 用途 |
| --- | --- |
| `idx_events_event_time` | 全局事件列表 |
| `idx_events_namespace` | 按命名空间查询事件 |
| `idx_events_regarding` | 按主要对象 UID 查询事件 |
| `idx_events_related` | 按次要对象 UID 查询事件，仅索引有次要对象的记录 |
| `idx_events_created_at` | 供后续保留策略按入库时间清理 |

回滚至版本 3 会删除事件表及全部历史事件，保留节点、实例和分配表。

## 乐观锁与事务

Repository 显式更新版本和时间，不依赖触发器。每次实际持久化变更都递增 `resource_version` 并设置 `updated_at`。仅当 Spec 实际变更时递增 `generation`。只修改标签、状态或删除标记时保持 generation 不变。相同值的重复请求不增加版本。

以修改实例期望状态为例，参数依次为目标状态、实例 UID 和客户端读到的版本。

```sql
UPDATE instances
SET desired_state = $1,
    generation = generation + 1,
    resource_version = resource_version + 1,
    updated_at = now()
WHERE uid = $2
  AND resource_version = $3
  AND desired_state IS DISTINCT FROM $1
RETURNING resource_version, generation;
```

没有返回行时需区分资源不存在、版本冲突和目标值未变化。需要精确分类的写操作在同一事务内先锁定目标行并检查版本和值。版本冲突由 HTTP 层映射为 409。

### 防止重复分配

```sql
CREATE UNIQUE INDEX uk_allocations_active_instance
ON allocations (instance_uid)
WHERE phase IN ('Reserved', 'Bound', 'Releasing');
```

部分唯一索引约束同一实例的有效分配数。不同实例竞争同一节点时，所有资源增减路径遵循相同的加锁顺序。

1. 在事务内先锁实例，再锁目标节点。若涉及多个同类对象，按 UID 排序加锁。
2. 复核实例版本、绑定、节点健康和已有分配。持有节点锁后再汇总有效分配，重新检查容量。
3. 在同一事务中写入分配与实例绑定。释放操作重复执行时不得重复扣减。
4. 提交后再与 Agent 或运行时交互。不要跨网络调用持有数据库行锁。

### 删除与引用

节点和实例先设置 `deletion_time`，清理完成后物理删除。清理期间名称仍被占用。当前有效引用优先使用外键约束。需要保留历史的引用通过 UID、名称快照及事务检查维护。删除节点或实例不得级联删除分配账目和事件。

分配释放后保留 Released 记录。事件按 UID 幂等追加，后续由保留策略定期清理。

## Repository 约定

- 使用 pgx/v5 原生参数化 SQL，查询显式列出字段。Repository 负责类型映射和持久化，统一区分不存在、版本冲突与唯一键冲突。
- 构造函数接收 [database.DBTX](../internal/database/dbtx.go)。启动时传入连接池，Repository 可跨请求复用。每次操作用 `database.Executor(ctx, r.db)` 选择执行器，有事务时使用当前事务，否则使用连接池。禁止将请求的事务写入共享 Repository 字段。
- 所有数据库调用传递 `context.Context`。在 `internal/repository/` 下按资源划分 `node.go`、`instance.go`、`allocation.go`、`event.go`，公共错误和扫描逻辑按需放入 `errors.go`、`scan.go`。

### Repository 错误处理

[公共错误](../internal/repository/errors.go) 使用 `errors.Is` 判断。包内的 `translateError` 保留原始错误链，可用 `errors.As` 获取 `*pgconn.PgError` 和约束名称。未识别的错误、取消和超时原样返回。数据库错误详情不得直接返回给 HTTP 客户端。

| 来源 | Repository 错误 |
| --- | --- |
| 单行查询无结果（`pgx.ErrNoRows`） | `ErrNotFound` |
| 唯一约束 23505 | `ErrAlreadyExists` |
| 外键约束 23503 | `ErrForeignKeyViolation` |
| 非空约束 23502、检查约束 23514 | `ErrConstraintViolation` |
| 死锁 40P01 | `ErrDeadlock` |
| 序列化失败 40001 | `ErrSerializationFailure` |
| 版本校验失败，由写入方法判断 | `ErrConflict` |
| 需要事务但上下文中没有事务，由调用方法判断 | `ErrTransactionRequired` |

条件更新应先区分版本冲突、资源不存在和内容未变化，再处理无返回行的结果。幂等追加事件时重复 UID 由 SQL 忽略。

Service 可对最外层事务返回的错误调用 `repository.IsRetryable`。它只识别死锁和序列化失败，也能识别提交阶段直接返回的 PostgreSQL 错误。取消或超时优先于重试。Repository 不执行重试，Service 需要检查请求上下文和操作的幂等性，再决定是否重试整个事务。

### 通过 Context 传递事务

Service 使用 [WithTx 或 WithTxOptions](../internal/database/transaction.go) 管理事务。回调接收携带 `pgx.Tx` 的 `context.Context`。所有参与调用都必须传递回调中的 ctx 或其派生上下文。使用外层原始 ctx 或 `context.Background()` 会绕开事务。

- 嵌套调用 `WithTx` 复用当前事务，不创建保存点。只有最外层负责提交或回滚。内层错误必须逐层返回，吞掉业务错误可能导致外层提交。
- 隔离级别、读写模式等选项由最外层 `WithTxOptions` 指定。嵌套调用传入非零选项会返回错误。
- 需要持有行锁的操作先用 `database.TxFromContext(ctx)` 检查事务，缺少事务时返回错误。不要通过连接池执行独立的 `SELECT ... FOR UPDATE`。
- 同一事务内串行执行数据库操作。回调结束后禁止继续使用事务上下文。事务期间不调用外部网络服务。

## 迁移机制

[mo-migrate](../cmd/migrate/main.go) 使用 tern/v2 和 pgx/v5。程序从 [migrations](../migrations/) 嵌入 SQL，部署时无需额外分发脚本。修改脚本后重新构建迁移程序和 Server，使用同一构建版本部署。

| 命令 | 行为 |
| --- | --- |
| `mo-migrate status` | 只读查询，输出数据库当前版本 current 和内嵌版本 latest |
| `mo-migrate up` | 逐个应用待执行版本。已是最新时不重复执行 |
| `mo-migrate down` | 显式回滚一个版本，当前版本为 0 时返回错误 |
| `mo-migrate goto N` | 将版本迁移至 N。低于当前版本会执行回滚，N 必须介于 0 和 latest 之间 |

配置参数放在命令之前，例如 `./bin/mo-migrate --config configs/server.yaml status`。不指定路径时使用默认值和环境变量。参数错误退出码为 2，连接或迁移失败为 1，成功为 0。

### 编写与发布

直接在 migrations 目录添加 `001_create_nodes.sql` 这类文件。编号从 001 开始，至少三位、连续且唯一。已发布文件保持不变，后续修改使用新编号。升级和回滚语句使用 tern 分隔行，下面仅示意格式。

```sql
CREATE TABLE migration_example (id BIGINT PRIMARY KEY);
---- create above / drop below ----
DROP TABLE migration_example;
```

默认每个版本单独使用事务，版本号随该版本一起提交。某一步失败时，该步回滚，之前已提交的版本仍保留。先运行 status 确认进度，再处理失败原因。执行 down 或向低版本 goto 前应检查数据备份、回滚脚本及应用兼容性。

### 权限与并发

- 迁移命令通过独立连接取得 PostgreSQL 会话级咨询锁，在锁内读取版本并计算目标，避免并发 down 根据相同的旧版本计算。tern 执行时还会取得自身的迁移锁。连接关闭时释放会话锁。
- 首次实际迁移时 tern 创建 `public.schema_migrations` 并维护唯一的版本记录。缺少该表时按版本 0 处理，空表、多行或负数版本视作异常。旧构建不能将超出其内嵌范围的数据库自动降级。
- Server 和 status 只读检查版本，版本表存在时需具备 SELECT 权限。迁移账号还需具备相应的建表、改表及写入权限。Server 仅在数据库版本与内嵌版本一致时启动 HTTP 服务。
- 可设置 `MO_TEST_PG_SOCKET` 指向独立 PostgreSQL 的 Unix 套接字目录，执行 `go test -count=1 ./internal/database`。测试使用 postgres 账号创建并清理独立测试库，需要建库权限。
