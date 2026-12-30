# mo-system

mo-system 是用 Go 开发的分布式计算资源调度平台。用户声明实例所需的资源和运行状态，控制平面选择宿主机，节点 Agent 通过 libvirt 管理 QEMU/KVM 虚拟机。

目前 Server 已支持启动、健康检查和优雅关闭。首期目标是让用户能创建一台虚拟机、查看调度结果和实际状态，并在停机或删除时安全回收资源。

[阅读系统设计](docs/design.md) · [数据库设计](docs/database.md) · [实例示例](docs/design.md#实例示例) · [首期验收](docs/design.md#首期验收)

## 本地运行 Server

构建需要 Go 1.27 和 Make。启动前请确保 PostgreSQL 可连接且目标数据库已存在。默认使用本机 5432 端口、用户 `postgres` 和数据库 `mo_system`。可通过 `MO_DATABASE_DATABASE`、`MO_DATABASE_USERNAME`、`MO_DATABASE_PASSWORD` 覆盖连接配置。

```sh
make build-server build-migrate
./bin/mo-migrate --config configs/server.yaml status
./bin/mo-migrate --config configs/server.yaml up
MO_SERVER_HOST=127.0.0.1 ./bin/mo-server --config configs/server.yaml
```

`make run-server` 会自动构建并使用同一份 YAML。直接运行二进制时可省略 `--config`，此时仅使用默认值和环境变量。环境变量优先级最高。示例配置默认监听所有 IPv4 接口，本地调试建议如上指定回环地址。

在另一个终端检查服务。

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
```

启动时数据库不可用会导致进程退出。运行期间数据库不可用时，`/readyz` 返回 503，`/healthz` 仍可返回 200。按 Ctrl+C 或发送 SIGTERM 可优雅关闭服务。

## 数据库迁移

`make migrate-status` 查看版本，`make migrate-up` 升级到当前构建内嵌的最新版本。两个目标均使用 `configs/server.yaml`，支持相同的环境变量覆盖。Server 启动时只检查版本，过旧或过新都会退出。新库从版本 0 开始，迁移 001 创建 `public.nodes`，迁移 002 创建 `public.instances`，迁移 003 创建 `public.allocations`，迁移 004 创建 `public.events`。首次启动 Server 前请先执行 `up`。

`make migrate-down` 显式回滚一步，可能删除数据。执行前请核对目标库和回滚 SQL。详见[迁移规范](docs/database.md#迁移机制)。

## 本地运行 Agent

`make build` 同时生成 `bin/mo-server`、`bin/mo-agent` 和 `bin/mo-migrate`。单独启动 Agent 可使用 `make run-agent`，也可以指定配置文件和节点名。

```sh
make build-agent
MO_AGENT_NAME=node-01 ./bin/mo-agent --config configs/agent.yaml
```

节点名称留空时使用宿主机名。当前 Agent 只执行配置加载、日志初始化和信号处理，可独立于 Server 和 PostgreSQL 启动。日志中的 Server 地址来自配置，尚未建立连接或注册节点。按 Ctrl+C 或发送 SIGTERM 可退出。
