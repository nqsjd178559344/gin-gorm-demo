# Go + Gin + GORM + MySQL 快速入门与每日任务计划

> 目标：通过一个“用户管理 + 文章管理”项目，掌握使用 Go、Gin、GORM、MySQL 开发后端接口的基本流程，并逐步理解分层、事务、鉴权和测试。
>
> 建议以 **CRUD 能运行为第一阶段目标**，不要等 Go 语法全部学完才开始写项目。以下为 14 天计划，未完成的任务可以顺延，但应尽量完成每天的“当日验收”。

---

## 一、学习路线

```text
Go 基础语法
    ↓
MySQL 基础与 SQL
    ↓
Gin 路由、参数绑定、JSON 响应、中间件
    ↓
GORM 模型、迁移、CRUD、条件查询、事务
    ↓
Gin + GORM + MySQL 完成用户管理 CRUD
    ↓
分层架构、关联查询、JWT 鉴权、测试、部署
```

### 1. Go 语言

- 变量、常量、基本数据类型
- `if`、`for`、`range`
- 函数、多返回值、`error`
- `slice`、`map`
- 结构体、方法、指针
- `package`、`go mod`
- 接口、`context`：先理解基本概念，再在项目中深入

### 2. Gin

- 路由与路由分组
- 路径参数、查询参数、JSON 参数
- 参数绑定与校验
- JSON、状态码、统一响应
- 中间件、日志、异常恢复

### 3. GORM

- 连接 MySQL、`AutoMigrate`
- `Create`、`First`、`Find`、`Updates`、`Delete`
- `Where`、`Order`、`Limit`、`Offset`
- 模型关联与 `Preload`
- 事务、连接池、`ErrRecordNotFound`

### 4. MySQL

- 建库、建表、字段类型、主键
- `SELECT`、`INSERT`、`UPDATE`、`DELETE`
- 唯一索引、普通索引、外键的基本概念
- 分页、排序、事务
- 使用 `EXPLAIN` 初步查看查询执行计划

---

## 二、环境准备

需要安装：

- Go 最新稳定版
- MySQL 8.x
- VS Code 或 GoLand
- 可选：Apifox、Postman 或其他接口测试工具

检查 Go：

```powershell
go version
```

如果依赖下载较慢，可设置 Go 模块代理：

```powershell
go env -w GOPROXY=https://goproxy.cn,direct
```

登录 MySQL 后创建数据库：

```sql
CREATE DATABASE gin_demo
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;
```

---

## 三、创建最小可运行项目

### 1. 初始化模块并安装依赖

```powershell
mkdir gin-gorm-demo
cd gin-gorm-demo
go mod init example.com/gin-gorm-demo
go get github.com/gin-gonic/gin
go get gorm.io/gorm
go get gorm.io/driver/mysql
```

### 2. 配置数据库连接环境变量

将 `你的密码` 替换为实际的 MySQL 密码：

```powershell
$env:MYSQL_DSN="root:你的密码@tcp(127.0.0.1:3306)/gin_demo?charset=utf8mb4&parseTime=True&loc=Local"
```

注意：该变量只在当前 PowerShell 终端有效。重新打开终端后，需要再次设置。

### 3. 编写 `main.go`

```go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type User struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	Name  string `gorm:"size:64;not null" json:"name"`
	Email string `gorm:"size:128;uniqueIndex" json:"email"`
}

var db *gorm.DB

func main() {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		log.Fatal("请先设置 MYSQL_DSN")
	}

	var err error
	db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("连接 MySQL 失败：", err)
	}

	if err := db.AutoMigrate(&User{}); err != nil {
		log.Fatal("数据库迁移失败：", err)
	}

	r := gin.Default()

	r.POST("/users", createUser)
	r.GET("/users", listUsers)

	if err := r.Run(":8080"); err != nil {
		log.Fatal("服务启动失败：", err)
	}
}

func createUser(c *gin.Context) {
	var req struct {
		Name  string `json:"name" binding:"required"`
		Email string `json:"email" binding:"required,email"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user := User{
		Name:  req.Name,
		Email: req.Email,
	}

	if err := db.Create(&user).Error; err != nil {
		log.Println(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建用户失败"})
		return
	}

	c.JSON(http.StatusCreated, user)
}

func listUsers(c *gin.Context) {
	var users []User

	if err := db.Order("id DESC").Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}

	c.JSON(http.StatusOK, users)
}
```

### 4. 启动与测试

整理依赖并启动：

```powershell
go mod tidy
go run .
```

另开一个 PowerShell 终端，创建用户：

```powershell
Invoke-RestMethod `
  -Uri http://localhost:8080/users `
  -Method Post `
  -ContentType "application/json" `
  -Body '{"name":"zhangsan","email":"zhangsan@example.com"}'
```

查询用户列表：

```powershell
Invoke-RestMethod -Uri http://localhost:8080/users
```

也可以直接查看 MySQL：

```sql
USE gin_demo;
SHOW TABLES;
SELECT * FROM users;
```

---

## 四、用户管理 CRUD 练习接口

在最小示例基础上补齐以下接口：

| 功能 | 方法与路径 | 主要知识点 |
|---|---|---|
| 创建用户 | `POST /users` | `Create`、参数校验、唯一邮箱冲突 |
| 用户列表 | `GET /users` | `Find`、排序 |
| 用户详情 | `GET /users/:id` | `First`、路径参数、记录不存在处理 |
| 更新用户 | `PUT /users/:id` | `Save`、`Model(...).Updates` |
| 删除用户 | `DELETE /users/:id` | `Delete` |
| 分页查询 | `GET /users?page=1&size=10` | `Count`、`Limit`、`Offset` |
| 姓名搜索 | `GET /users?name=zhang` | `Where`、`LIKE` |
| 状态筛选 | `GET /users?status=active` | 多条件组合查询 |

建议统一响应结构：

```json
{
  "code": 0,
  "message": "ok",
  "data": {}
}
```

分页列表可返回：

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "list": [],
    "total": 0,
    "page": 1,
    "size": 10
  }
}
```

---

## 五、14 天每日任务

### 第 1 天：开发环境与 Go 基础

- [ ] 安装 Go、MySQL 和编辑器
- [ ] 执行 `go version`，确认 Go 可用
- [ ] 创建数据库 `gin_demo`
- [ ] 学习变量、常量、基本类型、`if`、`for`
- [ ] 编写一个命令行程序，练习输入、计算和结果输出

**当日验收：** 能独立创建并运行一个 Go 文件，能解释 `go run` 与 `go build` 的区别。

### 第 2 天：函数、容器与错误处理

- [ ] 学习函数参数、返回值和多返回值
- [ ] 练习 `slice` 的增删遍历
- [ ] 练习 `map` 的读写、判断键是否存在和遍历
- [ ] 理解 `error`，编写并处理一个错误
- [ ] 完成命令行版“待办事项”：添加、列表、根据编号删除

**当日验收：** 程序不会因为非法编号直接崩溃，能输出明确的错误信息。

### 第 3 天：结构体、方法、指针与包

- [ ] 定义 `User` 结构体并创建实例
- [ ] 给结构体添加方法
- [ ] 理解指针在修改原值和避免复制时的作用
- [ ] 学习 `package`、`import`、`go mod`
- [ ] 将命令行待办事项拆分到至少两个包或文件

**当日验收：** 能说明值接收者与指针接收者的区别，并成功运行拆分后的程序。

### 第 4 天：MySQL 与 GORM 入门

- [ ] 练习 `CREATE TABLE`、`INSERT`、`SELECT`、`UPDATE`、`DELETE`
- [ ] 理解主键、唯一索引和普通索引
- [ ] 新建独立练习目录，连接 MySQL
- [ ] 定义 `User` 模型并执行 `AutoMigrate`
- [ ] 使用 GORM 完成单条创建、列表查询、按 ID 查询、更新和删除

**当日验收：** 能在 MySQL 中看到 GORM 创建的表和数据，并能解释模型字段与表字段的对应关系。

### 第 5 天：Gin 基础

- [ ] 创建一个不连接数据库的 Gin 项目
- [ ] 练习 GET、POST、PUT、DELETE 路由
- [ ] 读取路径参数、查询参数和 JSON 请求体
- [ ] 使用 `binding:"required"` 等校验规则
- [ ] 编写内存版用户接口，数据暂时保存在 `slice` 中
- [ ] 编写一个记录请求方法、路径和耗时的简单中间件

**当日验收：** 能通过接口工具完成内存用户的增删改查，并为不同错误返回合适的 HTTP 状态码。

### 第 6 天：Gin + GORM + MySQL 打通

- [ ] 运行本文的最小示例
- [ ] 将内存版用户列表替换为 MySQL 查询
- [ ] 将创建用户接口写入数据库
- [ ] 处理 JSON 参数绑定失败
- [ ] 观察一次请求从路由、Handler、GORM 到 MySQL 的完整过程

**当日验收：** 重启服务后用户数据仍然存在；参数错误时返回 400，数据库操作失败时返回 500。

### 第 7 天：完成用户管理 CRUD

- [ ] 实现 `GET /users/:id`
- [ ] 实现 `PUT /users/:id`
- [ ] 实现 `DELETE /users/:id`
- [ ] 单独处理 `gorm.ErrRecordNotFound`，返回 404
- [ ] 处理邮箱重复导致的创建失败
- [ ] 使用接口测试工具验证正常流程和异常流程

**当日验收：** 不看示例也能独立完成用户 CRUD；查询不存在的用户返回 404，而不是 500。

### 第 8 天：分页、搜索与统一响应

- [ ] 实现 `page`、`size` 分页参数，并设置合理默认值和上限
- [ ] 返回总条数 `total`
- [ ] 实现按姓名模糊搜索
- [ ] 实现按 ID 或创建时间排序
- [ ] 封装统一 JSON 响应
- [ ] 增加创建、更新请求 DTO，避免直接把数据库模型作为请求体

**当日验收：** 能验证分页总数、页码越界、空结果和搜索结果；接口响应结构保持一致。

### 第 9 天：项目分层与配置管理

- [ ] 按 `model`、`handler`、`service`、`repository` 拆分代码
- [ ] 将数据库初始化和路由初始化分别放到独立文件
- [ ] 通过参数传递 `*gorm.DB`，减少对全局变量的依赖
- [ ] 将 DSN、服务端口等配置改为从环境变量读取
- [ ] 为配置缺失或格式错误提供明确提示

**当日验收：** 项目拆分后仍能通过全部用户接口；能说明每一层的职责，以及 Handler 与 Repository 不应直接承担的工作。

### 第 10 天：模型关联与预加载

- [ ] 新增 `Post` 模型，一个用户拥有多篇文章
- [ ] 为文章添加 `UserID` 和必要索引
- [ ] 实现文章创建、列表、详情、修改和删除
- [ ] 使用 `Preload("User")` 查询文章作者
- [ ] 练习查询某用户的全部文章
- [ ] 可选：实现文章与标签的多对多关系

**当日验收：** 返回文章时能包含作者信息；能解释为什么关联查询可能产生 N+1 问题，以及 `Preload` 如何处理。

### 第 11 天：事务与数据一致性

- [ ] 设计“创建用户并初始化用户资料”的操作
- [ ] 使用 `db.Transaction` 保证两步同时成功或失败
- [ ] 主动制造一次失败，观察事务是否回滚
- [ ] 为常用查询字段添加索引
- [ ] 使用 `EXPLAIN` 查看姓名搜索或用户文章查询的执行计划

**当日验收：** 第二步失败时，第一步创建的数据也不会保留；能说出事务适合解决什么问题。

### 第 12 天：JWT 登录与权限控制

- [ ] 增加密码字段，使用 bcrypt 等算法保存密码哈希
- [ ] 实现注册、登录和 JWT 签发
- [ ] 实现鉴权中间件，校验 `Authorization: Bearer <token>`
- [ ] 将当前登录用户 ID 写入 `gin.Context`
- [ ] 限制用户只能修改或删除自己的文章
- [ ] 处理未登录 401 和无权限 403

**当日验收：** 错误密码不能登录；无 Token 不能访问受保护接口；用户 A 不能修改用户 B 的文章。

### 第 13 天：错误处理、日志与测试

- [ ] 集中处理业务错误，避免在每个 Handler 中重复拼接响应
- [ ] 区分参数错误、资源不存在、冲突、未授权和内部错误
- [ ] 使用标准库 `log/slog` 或日志库记录关键错误
- [ ] 为分页参数、密码校验等纯函数编写单元测试
- [ ] 为至少一个 Service 或 Handler 编写测试
- [ ] 检查日志中是否包含密码、完整 Token 等敏感信息

**当日验收：** `go test ./...` 能通过；数据库错误不会直接暴露给前端；关键失败请求有可排查的日志。

### 第 14 天：容器化、接口文档与综合项目

- [ ] 编写 Docker Compose 配置，一键启动 MySQL
- [ ] 整理启动命令、环境变量和数据库初始化说明
- [ ] 为主要接口编写请求示例或接入 Swagger
- [ ] 完成综合项目：用户、文章、分类或标签、分页搜索、登录鉴权
- [ ] 检查参数校验、越权访问、重复邮箱、删除不存在数据等边界情况
- [ ] 回顾并整理本项目中常用的 Gin、GORM 和 SQL 操作

**当日验收：** 按项目说明能从空数据库启动服务；能独立演示注册登录、用户管理、文章管理和权限控制。

---

## 六、每日执行与复盘方式

每天按以下顺序进行：

1. 阅读当天涉及的基础概念。
2. 手写代码，不直接复制完整项目。
3. 运行程序并观察结果。
4. 至少验证一次错误场景，而不只是成功场景。
5. 用自己的话记录当天遇到的问题和解决方法。
6. 完成“当日验收”后再进入下一天。

每日复盘模板：

```text
今日完成：
-

遇到的问题：
-

原因与解决方式：
-

仍不理解的内容：
-

明天需要继续确认的内容：
-
```

---

## 七、阶段完成标准

### 第一阶段：可以独立完成基础后端 CRUD

- 能创建 Go 模块并安装依赖
- 能连接 MySQL 并执行模型迁移
- 能定义路由、解析参数、校验请求体
- 能使用 GORM 完成增删改查、分页和条件查询
- 能处理 400、401、403、404、409、500 等常见响应
- 能通过接口工具验证成功和失败流程

### 第二阶段：具备基础工程化能力

- 能按职责拆分项目分层
- 能使用配置和依赖注入组织数据库对象
- 能处理模型关联、事务和权限控制
- 能编写基础测试和必要日志
- 能说明一次 HTTP 请求在项目中的完整调用链

---

## 八、新手常见问题

1. **DSN 建议保留 `parseTime=True`**，否则时间字段的解析和处理可能出现问题。
2. **GORM 使用结构体调用 `Updates` 时，零值默认不会更新**。需要更新 `0`、`false`、空字符串时，可使用 `map[string]interface{}` 或 `Select`。
3. **查询单条记录时单独处理 `gorm.ErrRecordNotFound`**，避免把“记录不存在”当成服务器内部错误。
4. **不要把数据库错误直接返回给前端**，详细错误记录到服务端日志，前端返回安全、明确的提示。
5. **不要拼接用户输入构造 SQL**，优先使用 GORM 的参数绑定或占位符。
6. **入门示例中的全局 `db` 只适合学习**，正式项目应通过初始化函数、结构体或依赖注入传递。
7. **生产环境不要只依赖 `AutoMigrate`**，应使用可审查、可回滚的数据库迁移方案。
8. **密码不能明文存储**，日志和响应中也不能返回密码或密码哈希。
9. **先保证功能正确，再优化目录和抽象**，不要为了“看起来高级”引入过多暂时用不到的组件。

---

## 九、官方学习文档

- Go 官方教程：<https://go.dev/tour/>
- Go 标准库文档：<https://pkg.go.dev/std>
- Gin 官方文档：<https://gin-gonic.com/docs/>
- GORM 官方文档：<https://gorm.io/docs/>
- MySQL 官方文档：<https://dev.mysql.com/doc/>

## 十、推荐你的实际学习顺序
不要同时学习所有技术，建议这样安排：
顺序	技术	预计学习时间	达成目标
1	Gin + GORM	2 周	独立 CRUD
2	Go 并发	2～3 周	Worker Pool
3	Docker	3～5 天	独立部署
4	日志 + 配置	3 天	工程化
5	Spark	3～4 周	分布式批处理
6	Kafka	1～2 周	异步消息
7	RPC	1 周	gRPC 通信
8	OTel	1 周	全链路观测


## 十一、Go + Spark 大规模车辆数据处理平台。
项目能力验收清单
项目验收进度
0/14
[ ] Gin 实现用户、设备、数据集 CRUD
[ ] GORM 实现事务、关联查询、分页
[ ] Go Worker Pool 实现并发任务执行
[ ] Context 实现任务超时和取消
[ ] 实现任务失败重试和幂等
[ ] Docker Compose 部署完整开发环境
[ ] Spark 处理 Parquet 数据
[ ] Spark 实现分布式 JOIN 和聚合
[ ] 通过 Spark UI 分析 Shuffle 和数据倾斜
[ ] Kafka 实现异步数据消息处理
[ ] gRPC 实现 Go 服务间通信
[ ] OTel 实现 Trace 和 Metrics
[ ] Grafana 展示任务、CPU、内存指标
[ ] 实现从数据上传到计算结果查询的完整链路

我对你的最终建议：

你不需要成为 Spark 底层源码开发者，也不需要成为 Go 运行时专家。

你的目标应该是：
- Go：能够独立设计和开发大型后端服务。
- Go 并发：能够独立设计可靠的并发任务处理系统。
- Spark：能够独立设计和优化大规模批处理任务。
- 分布式系统：理解消息传递、任务调度、数据分区和故障恢复。
- 工程化：能够部署、监控、排查和维护完整系统。
达到这个水平，你就不只是一个会写 Gin CRUD 的 Go 开发者，而是具备大型数据处理平台后端研发能力的工程师。
