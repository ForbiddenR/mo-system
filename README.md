# mo-system

mo-system 是用 Go 开发的分布式计算资源调度平台。用户声明实例所需的资源和运行状态，控制平面选择宿主机，节点 Agent 通过 libvirt 管理 QEMU/KVM 虚拟机。

目前 Server 已支持启动、健康检查和优雅关闭。首期目标是让用户能创建一台虚拟机、查看调度结果和实际状态，并在停机或删除时安全回收资源。

[阅读系统设计](docs/design.md) · [实例示例](docs/design.md#实例示例) · [首期验收](docs/design.md#首期验收)

## 本地运行 Server

构建需要 Go 1.27 和 Make。启动前请确保 PostgreSQL 可连接且目标数据库已存在。默认使用本机 5432 端口、用户 `postgres` 和数据库 `mo_system`。可通过 `MO_DATABASE_DATABASE`、`MO_DATABASE_USERNAME`、`MO_DATABASE_PASSWORD` 覆盖连接配置。

```sh
make build-server
MO_SERVER_HOST=127.0.0.1 ./bin/mo-server --config configs/server.yaml
```

`make run-server` 会自动构建并使用同一份 YAML。直接运行二进制时可省略 `--config`，此时仅使用默认值和环境变量。环境变量优先级最高。示例配置默认监听所有 IPv4 接口，本地调试建议如上指定回环地址。

在另一个终端检查服务。

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
```

启动时数据库不可用会导致进程退出。运行期间数据库不可用时，`/readyz` 返回 503，`/healthz` 仍可返回 200。按 Ctrl+C 或发送 SIGTERM 可优雅关闭服务。

## 本地运行 Agent

`make build` 同时生成 `bin/mo-server` 和 `bin/mo-agent`。单独启动 Agent 可使用 `make run-agent`，也可以指定配置文件和节点名。

```sh
make build-agent
MO_AGENT_NAME=node-01 ./bin/mo-agent --config configs/agent.yaml
```

节点名称留空时使用宿主机名。当前 Agent 只执行配置加载、日志初始化和信号处理，可独立于 Server 和 PostgreSQL 启动。日志中的 Server 地址来自配置，尚未建立连接或注册节点。按 Ctrl+C 或发送 SIGTERM 可退出。
