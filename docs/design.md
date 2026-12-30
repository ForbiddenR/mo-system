# mo-system 系统设计

本文记录当前设计，接口、目录和数据表均为草案。自研组件统一使用 Go。首期支持 Linux 宿主机上的 QEMU/KVM 虚拟机，后续按需接入 containerd、普通进程和 Firecracker。

## 控制平面与节点

参考 Kubernetes 的声明式 API、调度器和控制器设计。初期将 API Server、Scheduler 和 Controller Manager 放在同一个 Go 进程中，分别运行，独立部署节点 Agent 和命令行客户端。部署无需 Kubernetes 集群。

```mermaid
flowchart TB
    CLI[CLI 或其他客户端] -->|HTTP / JSON| API
    subgraph Server[控制平面]
        API[Gin API Server] --> S[Service]
        Scheduler --> S
        Controller[Controller Manager] --> S
        RPC[gRPC 服务] --> S
        S --> R[Repository]
    end
    R -->|pgx/v5| DB[(PostgreSQL)]
    Agent[每台宿主机一个 Agent] <-->|gRPC / Protobuf| RPC
    Agent --> Runtime[Runtime 接口]
    Runtime --> libvirt --> KVM[QEMU / KVM]
```

| 组件 | 职责 |
| --- | --- |
| API Server | Gin 中间件处理公共逻辑，Handler 解析请求、校验参数并返回 HTTP 响应 |
| Service / Repository | Service 维护业务约束和事务边界，Repository 使用 pgx/v5 执行参数化原生 SQL |
| Scheduler | 为待运行的实例过滤节点、评分，在事务内预留资源并绑定节点 |
| Controller Manager | 对比期望状态和上报状态，处理重试、节点失联和删除收尾 |
| Agent | 注册节点、发送心跳、拉取本节点的期望状态，通过运行时执行操作并上报结果 |
| CLI | 调用 HTTP API，支持提交资源清单、查询状态和删除实例 |

### 技术选型

| 用途 | 选型 |
| --- | --- |
| HTTP | `github.com/gin-gonic/gin` |
| 数据访问 | `github.com/jackc/pgx/v5` 和 `pgxpool`，使用 PostgreSQL，直接编写 SQL |
| 节点通信 | `google.golang.org/grpc` 和 Protobuf，生产环境使用双向 TLS 验证节点身份 |
| 虚拟化 | 优先评估 `github.com/digitalocean/go-libvirt`，通过本机 Unix Socket 连接 libvirt，用 `libvirt.org/go/libvirtxml` 构造域配置 |
| 配置与运维 | YAML、Cobra、`log/slog`、Prometheus |

首期由 PostgreSQL 保存集群状态。可用 LISTEN / NOTIFY 唤醒控制器，启动时和定期扫描数据库以恢复漏掉的事件。无需额外部署消息队列、Redis 或 etcd。

## 资源模型

- **Node** 记录节点身份、标签、可用运行时、架构、总容量、可分配容量、心跳时间和就绪状态。
- **Instance** 是最小调度单元。`metadata` 标识对象，`spec` 表达用户意图，`status` 返回系统观察到的状态。
- **Allocation** 记录实例 UID、节点和已预留资源。调度使用预留量，监控使用实际用量。
- **Event** 记录调度、启动、失败和回收等事件，关联对象 UID 与发生时间。

后续引入 Namespace 和 ResourceQuota 管理租户与配额，Workload 管理副本，Volume 和 Network 管理存储与网络。

### 实例示例

以下为 CLI 提交的 YAML 草案。CLI 转换为 JSON 后提交给 Gin。首期 API 仅使用默认命名空间，实例名在该范围内唯一。

```yaml
apiVersion: compute/v1
kind: Instance
metadata:
  name: vm-001
  namespace: default
spec:
  runtime: kvm
  desiredState: Running
  restartPolicy: Always
  image: ubuntu-24.04
  nodeSelector:
    region: shanghai
  resources:
    requests:
      cpuMilli: 4000
      memoryBytes: 8589934592
      diskBytes: 107374182400
    limits:
      cpuMilli: 4000
      memoryBytes: 8589934592
  vm:
    vcpus: 4
```

该实例配置 4 个 vCPU、8 GiB 内存和 100 GiB 磁盘。1000 毫核代表一个逻辑 CPU 的计算时间。vCPU 数量决定客户机看到的处理器数量，CPU 配额限制执行时间，独占核心需要额外的绑核和隔离策略。

`requests` 用于准入和调度，`limits` 用于运行时限制。首期虚拟机启动内存取自 `resources.requests.memoryBytes`，该值必须大于零，且与 `resources.limits.memoryBytes` 相等。节点可分配容量要扣除宿主机预留，调度还要计入每台虚拟机的额外开销。磁盘容量与 IOPS、带宽分别管理。

系统分配 UID 和资源版本。每次修改 spec 时增加 generation。Agent 上报已处理的 observedGeneration、实际阶段、IP 和错误原因。客户端不能写入绑定节点或运行状态。

## 从提交到运行

1. API Server 校验规格、镜像引用和资源单位，保存期望状态并返回实例 UID。创建成功仅代表请求已持久化。
2. Scheduler 选取期望运行且尚未绑定的实例。Filter 检查节点就绪状态、架构、运行时、标签和剩余资源。Score 首期优先选择 CPU、内存剩余比例较高的节点，同分按节点 ID 排序。
3. Reserve 和 Bind 在同一事务内完成。按固定顺序锁定实例和目标节点，重新检查实例版本、绑定状态、节点健康和容量，再写入分配记录和绑定。竞争失败时回滚并重新选点。
4. Agent 获取绑定给本节点的实例，按 UID 查找已有虚拟机，准备磁盘和网络，生成域 XML，通过 libvirt 定义并启动虚拟机。数据库事务不跨越这些外部调用。
5. Agent 上报实际状态。服务端校验节点身份、实例 UID、绑定和版本，防止迟到的报告覆盖新状态。控制器持续检查差异，并对暂时性错误退避重试。

没有合适节点时，实例保留在 Pending，记录具体原因，在资源变化或定时重试时重新调度。

### 停机、删除和异常恢复

| 场景 | 处理方式 |
| --- | --- |
| 停机 | 将期望状态改为 Stopped。确认关机后释放 CPU 和内存，保留磁盘及其节点位置。再次启动前重新检查容量 |
| 删除 | 标记删除时间。Agent 确认域已停止并移除后，按卷保留策略清理存储，再结清分配记录并完成删除 |
| Agent 重启或请求重复 | 按 UID 对照 libvirt 实际状态，已完成的操作直接返回结果 |
| 节点心跳超时 | 标记节点不可调度，实例状态设为 Unknown，保留原分配。确认原实例已停止或完成节点隔离前，禁止在其他节点重复启动 |
| 控制平面重启 | 从 PostgreSQL 恢复待处理对象，与 Agent 上报的实际状态重新核对 |

## 存储与并发

字段映射、资源账目和事务规则见[数据库设计规范](database.md)。

建议使用 `nodes`、`instances`、`allocations`、`events` 四张核心表。名称、状态、版本、节点 ID 和资源计数使用可索引的类型化列，标签及运行时扩展配置使用 JSONB。

- 使用 `pgxpool.Pool` 管理连接，Service 通过 `database.WithTx` 或 `database.WithTxOptions` 划定事务边界。Repository 使用回调传入的 `context.Context` 取得同一个 `pgx.Tx`。
- 用 `resource_version` 做乐观锁，更新冲突返回 HTTP 409。对实例 UID 建立唯一的有效分配约束，避免重复扣减。
- 多个调度工作线程可以用 `FOR UPDATE SKIP LOCKED` 领取任务。所有修改节点资源的路径都要持有对应节点行锁，并在锁内复核可分配量。

## HTTP API 草案

统一前缀为 `/api/v1`。启动、停止和删除均异步执行，客户端通过实例详情和事件观察进度。

| 方法 | 路径 | 行为 |
| --- | --- | --- |
| GET | `/nodes`、`/nodes/:name` | 查看容量、已分配量和健康状态 |
| POST | `/instances` | 提交实例规格 |
| GET | `/instances`、`/instances/:name` | 查看期望状态和实际状态 |
| PUT / PATCH | `/instances/:name` | 按版本更新允许修改的字段 |
| POST | `/instances/:name/start`、`/instances/:name/stop` | 设置期望运行状态，重复调用保持幂等 |
| DELETE | `/instances/:name` | 请求删除，等待清理完成 |
| GET | `/events`、`/resources` | 查询事件及集群资源汇总 |

重启和迁移后续作为独立操作建模，需要操作 ID 以区分重试与新请求。

## Go 工程布局

```text
cmd/
  server/         控制平面入口
  agent/          节点入口
  migrate/        数据库迁移入口
  computectl/     命令行入口
api/v1/           对外资源类型
proto/            Agent 通信协议
internal/
  apiserver/      Gin 路由、中间件、Handler 和请求响应类型
  service/        业务规则与事务
  repository/     pgx 查询和持久化
  database/       连接池初始化
  scheduler/      调度框架、队列、过滤与评分插件
  controller/     实例和节点控制器
  agent/          注册、心跳、采集和执行
  runtime/        公共接口和 libvirt 实现
  network/        网络管理
  storage/        磁盘与卷管理
pkg/client/       Go API 客户端
migrations/       PostgreSQL 迁移脚本
configs/          配置样例
deployments/      部署文件
```

Runtime 接口覆盖创建、启动、停止、删除、列举、查询、资源调整和指标采集。快照和迁移使用可选接口。节点注册时声明能力，调度器据此排除不兼容节点。

## 首期验收

1. 启动 Server 并注册两个 Agent，通过 API 查看节点容量和心跳。
2. 提交示例实例，验证节点选择、资源预留、libvirt 域状态与 API 返回一致。
3. 并发提交超过剩余容量的请求，确认不会超配，未绑定实例能查到等待原因。
4. 重启 Server 或 Agent，确认不会重复创建虚拟机或重复预留资源。
5. 验证停机、再次启动、删除后的资源账目，模拟节点失联并确认不会重复启动。

实现前仍需确定镜像来源、首期网络接入方式、磁盘保留策略和节点失联阈值。后续再扩展动态调额、其他运行时、多租户权限、分布式存储、热迁移和高可用。
