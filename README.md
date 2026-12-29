# mo-system

mo-system 是用 Go 开发的分布式计算资源调度平台。用户声明实例所需的资源和运行状态，控制平面选择宿主机，节点 Agent 通过 libvirt 管理 QEMU/KVM 虚拟机。

项目处于设计阶段。首期目标是让用户能创建一台虚拟机、查看调度结果和实际状态，并在停机或删除时安全回收资源。

[阅读系统设计](docs/design.md) · [实例示例](docs/design.md#实例示例) · [首期验收](docs/design.md#首期验收)
