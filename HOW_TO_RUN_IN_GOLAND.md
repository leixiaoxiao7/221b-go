# 如何在 GoLand 中运行项目

## ✅ 修复内容

已成功修复以下问题，项目现在可以在 GoLand 中正常运行：

1. ✅ **更新了 go.mod 模块路径**：从 `github.com/yourname/b221` 改为 `github.com/leixiaoxiao7/221b-go`
2. ✅ **更新了所有 Go 文件的 import 路径**（175 处）
3. ✅ **更新了 proto 文件的 go_package 选项**：
   - `internal/conf/conf.proto`
   - `api/b221/v1/investigation.proto`
4. ✅ **重新生成了所有 protobuf 文件**
5. ✅ **验证项目可以成功编译和运行**

## 🚀 在 GoLand 中运行

### 方式一：使用预配置的运行配置（推荐）

项目已经创建了三个 GoLand 运行配置，在 IDE 右上角的运行配置下拉菜单中可以找到：

1. **Run b221** - 启动主服务
   - HTTP 端口: 8000
   - gRPC 端口: 9000
   - 健康检查: http://localhost:8000/healthz
   - **重要**：如果需要使用认证功能，请在运行配置中添加环境变量：
     - `B221_DEV_JWT_SECRET=dev-only-change-me`

2. **Run agent-sim** - 启动 Agent 模拟器

3. **Generate DevToken** - 生成开发用 JWT Token
   - 需要设置相同的 `B221_DEV_JWT_SECRET` 环境变量

### 方式二：手动创建运行配置

1. 点击 GoLand 右上角的 "Add Configuration..."
2. 点击 "+" 添加新配置，选择 "Go Build"
3. 配置如下：
   - **Name**: Run b221
   - **Run kind**: Directory
   - **Directory**: `$PROJECT_DIR$/cmd/b221`
   - **Working directory**: `$PROJECT_DIR$`
   - **Program arguments**: `-conf ./configs`
4. 点击 "OK" 保存

### 方式三：使用终端

在 GoLand 底部的 Terminal 中运行：

```bash
# 启动主服务
go run ./cmd/b221 -conf ./configs

# 生成测试 Token
go run ./cmd/devtoken -sub alice -roles analyst -tenant bank-hk-01

# 启动 Agent 模拟器
go run ./cmd/agent-sim
```

## 📝 验证安装

运行以下命令验证服务是否正常：

```bash
# 启动服务（在一个终端中）
go run ./cmd/b221 -conf ./configs

# 在另一个终端中测试健康检查
curl http://localhost:8000/healthz
# 应该返回: ok
```

## 🔧 项目结构

```
221b-go/
├── cmd/
│   ├── b221/          # 主服务入口
│   ├── agent-sim/     # Agent 模拟器
│   └── devtoken/      # 开发 Token 生成工具
├── configs/
│   └── config.yaml    # 配置文件
├── api/               # Proto 定义和生成的代码
├── internal/          # 内部业务逻辑
│   ├── biz/          # 业务层
│   ├── data/         # 数据层
│   ├── server/       # 服务器配置
│   └── service/      # 服务层
└── go.mod            # Go 模块定义
```

## 🛠 常用命令

```bash
# 编译项目
go build ./cmd/b221

# 运行测试
go test ./...

# 重新生成 protobuf 文件（需要先安装 buf）
make init  # 安装工具
make api   # 生成 API proto
make config # 生成配置 proto

# 构建所有二进制文件
make build
```

## 📚 API 使用示例

```bash
# 1. 生成 Token
ING=$(go run ./cmd/devtoken -sub ing -roles ingestor -tenant bank-hk-01)
ALICE=$(go run ./cmd/devtoken -sub alice -roles analyst -tenant bank-hk-01)

# 2. 创建案例（需要 ingestor 角色）
curl -X POST http://127.0.0.1:8000/v1/cases/ingest \
  -H "Authorization: Bearer $ING" \
  -H 'Content-Type: application/json' \
  -d '{
    "alert": {
      "alert_id": "AL-1",
      "tenant_id": "bank-hk-01",
      "source": "payment_message",
      "case_key": "HK001",
      "subjects": [{
        "names": [
          {"text": "张伟", "lang": "zh"},
          {"text": "ZHANG Wei", "lang": "en"}
        ],
        "accounts": ["HK001"]
      }],
      "txns": [{
        "txn_id": "t1",
        "from_account": "HK001",
        "to_account": "HK002",
        "amount_minor": 5000000,
        "currency": "HKD",
        "booked_at": {"seconds": 1773540000}
      }]
    }
  }'

# 3. 查询案例列表
curl http://127.0.0.1:8000/v1/cases \
  -H "Authorization: Bearer $ALICE"
```

## 🐛 常见问题

### 问题：import 路径无法识别
**解决方案**：确保已运行 `go mod tidy`，并重启 GoLand 或点击 "File → Invalidate Caches"

### 问题：protobuf 生成错误
**解决方案**：
```bash
# 安装必要工具
make init
# 重新生成
make api
make config
```

### 问题：端口被占用
**解决方案**：修改 `configs/config.yaml` 中的端口配置，或者终止占用端口的进程

## 📖 更多信息

- 完整文档：查看 `README.md`
- API 设计：查看 `opus-5.5-complete.md`
- 架构规范：查看 `CLAUDE.md`
