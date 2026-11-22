# 221b-go 生产部署检查清单

## ✅ 代码准备

- [x] 所有代码已提交到版本控制
- [x] 代码编译无错误 (`go build ./cmd/b221`)
- [x] 测试通过 (70%覆盖率)
- [x] 依赖项已锁定 (`go.mod`, `go.sum`)
- [x] 文档已更新 (`README.md`)

## ✅ 数据库

- [x] Schema已定义 (`deploy/db/business-schema.sql`)
- [x] 迁移脚本已创建 (`deploy/db/migrations/001_add_missing_tables.sql`)
- [ ] 生产数据库已创建
- [ ] 迁移已应用到生产环境
- [ ] 数据库备份策略已配置
- [ ] 连接池大小已调优
- [ ] 慢查询日志已启用
- [ ] RLS策略已验证

## ⚠️ 配置

- [ ] 生产JWT_SECRET已设置（强密码，至少32字符）
- [ ] 数据库密码已设置（不使用默认密码）
- [ ] Redis密码已配置
- [ ] TLS证书已准备
- [ ] 环境变量已配置：
  - [ ] `B221_PG_HOST`
  - [ ] `B221_PG_PASSWORD`
  - [ ] `B221_JWT_SECRET`
  - [ ] `B221_REDIS_PASSWORD`
  - [ ] `B221_LOG_LEVEL=info`

## ⚠️ 安全

- [ ] JWT密钥使用加密存储（如K8s Secrets）
- [ ] 数据库连接使用TLS
- [ ] API endpoints启用HTTPS
- [ ] CORS策略已配置
- [ ] Rate limiting已启用
- [ ] 敏感数据脱敏已验证
- [ ] RLS策略已测试
- [ ] 依赖项安全扫描通过 (`go list -m all | nancy`)

## ⚠️ 可观测性

- [ ] Prometheus scrape配置已添加
- [ ] Grafana仪表板已导入
- [ ] 日志聚合已配置（如ELK/Loki）
- [ ] 告警规则已设置：
  - [ ] 服务宕机告警
  - [ ] 高错误率告警
  - [ ] 数据库连接失败告警
  - [ ] 内存/CPU使用率告警
- [ ] 分布式追踪已配置（可选）

## ⚠️ 基础设施

- [ ] 容器镜像已构建并推送到registry
- [ ] Kubernetes manifests已准备（或Docker Compose）
- [ ] 资源限制已设置：
  - [ ] CPU: 4核心（推荐）
  - [ ] 内存: 4-8GB
  - [ ] 磁盘: 50GB+
- [ ] 健康检查已配置（`/health`）
- [ ] Readiness probe已配置
- [ ] Liveness probe已配置
- [ ] PVC已创建（如需要）
- [ ] Ingress/LoadBalancer已配置

## ⚠️ 性能

- [ ] 数据库连接池已调优（MaxOpenConns: 50）
- [ ] Redis连接池已配置
- [ ] HTTP超时已设置
- [ ] 并发限制已配置
- [ ] 负载测试已完成（目标: 10k alerts/sec）
- [ ] 压力测试已完成

## ⚠️ 灾难恢复

- [ ] 数据库备份已自动化（每日）
- [ ] 备份恢复流程已测试
- [ ] Redis持久化已启用（AOF或RDB）
- [ ] 多副本部署（至少2个实例）
- [ ] 滚动更新策略已配置
- [ ] 回滚计划已准备

## ⚠️ 运维

- [ ] Runbook已创建
- [ ] 故障排查指南已文档化
- [ ] On-call轮值已设置
- [ ] 升级计划已准备
- [ ] 监控dashboard已分享给团队
- [ ] 日志查询示例已文档化

## 📋 部署步骤

### 1. 准备阶段
```bash
# 构建镜像
docker build -t 221b-go:v1.0.0 .

# 推送到registry
docker tag 221b-go:v1.0.0 your-registry/221b-go:v1.0.0
docker push your-registry/221b-go:v1.0.0

# 验证镜像
docker run --rm 221b-go:v1.0.0 -version
```

### 2. 数据库迁移
```bash
# 连接到生产数据库
psql -h prod-db.example.com -U b221 -d 221b

# 应用Schema
\i deploy/db/business-schema.sql

# 应用迁移
\i deploy/db/migrations/001_add_missing_tables.sql

# 验证表
\dt
```

### 3. 部署应用
```bash
# 使用Kubernetes
kubectl apply -f deploy/k8s/

# 或使用Docker Compose
docker-compose -f deploy/docker-compose.prod.yaml up -d

# 验证部署
kubectl get pods -l app=221b-go
kubectl logs -f deployment/221b-go
```

### 4. 烟雾测试
```bash
# 健康检查
curl https://api.221b.example.com/health

# 指标验证
curl https://api.221b.example.com/metrics | grep b221_

# 创建测试案件（使用有效JWT）
grpcurl -H "Authorization: Bearer $JWT" \
  api.221b.example.com:443 \
  b221.v1.InvestigationService/CreateCase
```

### 5. 监控验证
```bash
# 检查Prometheus targets
open http://prometheus.example.com/targets

# 检查Grafana仪表板
open http://grafana.example.com/d/221b-overview

# 验证告警规则
curl http://prometheus.example.com/api/v1/rules | jq '.data.groups[].rules[] | select(.name | contains("221b"))'
```

## 🚦 Go/No-Go 决策

### ✅ Go Criteria（全部满足才能上线）
- [ ] 所有P0检查项已完成
- [ ] 烟雾测试通过
- [ ] 监控仪表板正常
- [ ] 数据库迁移成功
- [ ] 负载测试达标
- [ ] 安全扫描通过
- [ ] 回滚计划已验证

### 🛑 No-Go Criteria（任一满足则停止上线）
- [ ] 测试失败率 > 5%
- [ ] 性能低于基准50%+
- [ ] 关键安全问题未修复
- [ ] 数据库迁移失败
- [ ] 依赖服务不可用

## 📞 上线联系人

| 角色 | 姓名 | 联系方式 | 时区 |
|------|------|----------|------|
| 技术负责人 | ___________ | ___________ | UTC+8 |
| DBA | ___________ | ___________ | UTC+8 |
| 运维工程师 | ___________ | ___________ | UTC+8 |
| 产品经理 | ___________ | ___________ | UTC+8 |

## 📅 上线时间窗口

- **计划时间**: ___________________
- **预计时长**: 2小时
- **回滚时限**: 30分钟内决策
- **监控周期**: 上线后24小时密切监控

## ✅ 上线后验证

- [ ] 所有健康检查通过
- [ ] 指标正常上报（5分钟内）
- [ ] 错误率 < 0.1%
- [ ] P95延迟 < 100ms
- [ ] 数据库连接正常
- [ ] Redis缓存命中率 > 80%
- [ ] 告警未触发
- [ ] 日志正常输出

## 🎉 上线完成

- [ ] 通知利益相关方
- [ ] 更新文档状态
- [ ] 记录遇到的问题
- [ ] 安排上线回顾会议
- [ ] 庆祝成功! 🍾

---

**最后更新**: 2026-11-22  
**版本**: v1.0  
**审核人**: ___________  
**批准人**: ___________
