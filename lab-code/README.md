# 五个实验的代码

本目录包含实验指南中五个实验所需的全部代码与部署文件。

| 目录 | 对应实验 | 内容 |
|---|---|---|
| `slether/` | 实验一 实时对战 | 服务端 `server/`、浏览器客户端 `client/` |
| `Lab1/` | 实验二 双人联机 | 学生版代码（含待填空 TODO）与自动测试 |
| `Lab2/` | 实验三 并发控制 | 学生版代码（含待填空 TODO）与自动测试 |
| `Lab3/` | 实验四 多地图多节点 | 学生版代码（含待填空 TODO）与自动测试 |
| `Lab4/` | 实验五 容器编排 | 完整代码、自动测试、Dockerfile 与 Kubernetes YAML |

## 获取方式

```bash
git clone https://github.com/njunetsys/ylsfcc.git
cd ylsfcc/lab-code
```

也可以只下载本目录：打开 `https://github.com/njunetsys/ylsfcc/tree/main/lab-code`，点「Go to file」旁的下拉菜单选择「Download ZIP」。

## 版本要求

- 实验一 Slether 需要 Go 1.25 及以上，首次编译需要联网拉取依赖。
- 实验二至实验五需要 Go 1.21 及以上。

## 实验五部署文件

`Lab4/` 目录内已包含：

- `Dockerfile`：多阶段构建，用 `--build-arg COMPONENT=gateway|coordinator|map` 选择组件。
- `kind-config.yaml`：单节点集群配置，把宿主机 30910 端口映射到集群。
- `lab4.yaml`：五个业务 Deployment、Redis StatefulSet、Service、HPA。
- `metrics-server.yaml`：HPA 所需的指标服务。
- `build_and_load.sh`：构建三个镜像并导入 kind 集群。在 `Lab4/` 目录执行 `bash build_and_load.sh` 即可。

这些文件已在一台单节点 kind 集群上完整验证：六个 Pod 全部 Running，NodePort 30910 可访问，HPA 就位，删除网关 Pod 后约 15 秒自动恢复。
