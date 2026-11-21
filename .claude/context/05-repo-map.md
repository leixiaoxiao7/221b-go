# 仓库结构地图 (Repository Map)

> 本仓库文件地图（独立工作区，无上级 softwares）

## 工作区说明

**重要**：工作区根即本仓库

**不存在**：
- `../221b`
- `../techs`
- `../examples`

## 核心文件

| 路径 | 作用 |
|------|------|
| `opus-5.5-complete.md` | §0.1 总规则、§1 冻结、§3 依赖、§5 契约、§6 M0–M5、§8 坑点、文件二测试清单 |
| `AGENTS.md` | Agent 入口说明 |
| `docs/PROGRESS.md` | 每里程碑完成后更新（可新建） |
| `testdata/scenario_mule.json` | 已冻结（与 complete §5.6 一致） |
| `api/b221/v1/investigation.proto` | M0 起，全文见 complete §5.1 |

## 项目起步

**基础**：克隆 **go-kratos/kratos-layout**（v3）

**不要**：依赖本机 `examples/blog`

## 参考文档

**只读本仓库内**：`opus-5.5.md`

**不要用**：`开发计划.md` 里的 `api/221b` 或四 proto 文件布局
