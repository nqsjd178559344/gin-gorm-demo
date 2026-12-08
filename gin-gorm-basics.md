# Gin + GORM 基础写法速查表

> 适用于 Go + Gin + GORM + MySQL 入门项目。优先掌握标注“常用”的写法。

## 一、Gin 基础

### 1. 路由与启动

| 功能 | 写法 | 说明 |
|---|---|---|
| 创建路由引擎 | `r := gin.Default()` | 自带日志和异常恢复中间件 |
| 启动服务 | `r.Run(":8080")` | 默认监听 8080 |
| GET | `r.GET("/users", listUsers)` | 查询列表或详情 |
| POST | `r.POST("/users", createUser)` | 创建数据 |
| PUT | `r.PUT("/users/:id", updateUser)` | 更新数据 |
| PATCH | `r.PATCH("/users/:id", patchUser)` | 局部更新 |
| DELETE | `r.DELETE("/users/:id", deleteUser)` | 删除数据 |
| 路由分组 | `api := r.Group("/api/v1")` | 常用于版本管理 |
| 分组路由 | `api.GET("/users", listUsers)` | 实际路径为 `/api/v1/users` |
| 全局中间件 | `r.Use(Logger())` | 对所有路由生效 |
| 分组中间件 | `api.Use(AuthMiddleware())` | 只对该分组生效 |
| 未匹配路由 | `r.NoRoute(handler)` | 自定义 404 响应 |

### 2. 获取请求参数

| 功能 | 写法 | 说明 |
|---|---|---|
| 路径参数 | `idStr := c.Param("id")` | 对应 `/users/:id` |
| 查询参数 | `name := c.Query("name")` | 对应 `?name=zhang` |
| 查询参数默认值 | `page := c.DefaultQuery("page", "1")` | 参数不存在时使用默认值 |
| 请求头 | `token := c.GetHeader("Authorization")` | 常用于 JWT |
| 表单值 | `name := c.PostForm("name")` | 表单提交 |
| 绑定 JSON | `err := c.ShouldBindJSON(&req)` | 解析并校验 JSON |
| 绑定查询参数 | `err := c.ShouldBindQuery(&req)` | 配合 `form` 标签 |
| 绑定路径参数 | `err := c.ShouldBindUri(&req)` | 配合 `uri` 标签 |

路径参数转数字：

```go
id, err := strconv.ParseUint(c.Param("id"), 10, 64)
if err != nil {
    c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 ID"})
    return
}
```

`strconv` 是 Go 标准库，用于字符串和基本数值类型之间的转换，使用前需要导入：

```go
import "strconv"
```

常用方法：

| 功能 | 写法 | 说明 |
|---|---|---|
| 字符串转 `int` | `page, err := strconv.Atoi("1")` | 常用于 `page`、`size` 等查询参数 |
| 字符串转无符号整数 | `id, err := strconv.ParseUint("1", 10, 64)` | 不接受负数，常用于主键 ID |
| 字符串转有符号整数 | `n, err := strconv.ParseInt("-1", 10, 64)` | 可以解析负数 |
| `int` 转字符串 | `s := strconv.Itoa(1)` | 不需要接收 `error` |
| 整数转字符串 | `s := strconv.FormatInt(1, 10)` | 第二个参数表示进制，`10` 为十进制 |

`ParseUint(s, 10, 64)` 的三个参数依次是：待转换字符串、进制、结果位数；返回值类型是 `uint64`。

注意：

- 转换失败时必须检查 `err`，不能继续使用转换结果。
- `ParseUint("0", 10, 64)` 不会报错；如果 ID 必须大于 `0`，还需要额外判断 `id == 0`。
- `Atoi` 适合转换 `int`，`ParseInt` 和 `ParseUint` 更适合需要指定位数或处理正负数的场景。

### 3. 请求结构体与校验

```go
type CreateUserRequest struct {
    Name  string `json:"name" binding:"required,min=2,max=64"`
    Email string `json:"email" binding:"required,email"`
    Age   int    `json:"age" binding:"gte=0,lte=150"`
}
```

常用校验规则：

| 规则 | 含义 |
|---|---|
| `required` | 不能为空 |
| `email` | 必须是合法邮箱 |
| `min=2` | 字符串最小长度或数字最小值 |
| `max=64` | 字符串最大长度或数字最大值 |
| `gte=0` | 大于等于 0 |
| `lte=150` | 小于等于 150 |
| `oneof=active disabled` | 必须是枚举值之一 |
| `omitempty` | 为空时跳过后续校验 |

查询参数结构体：

```go
type ListUsersRequest struct {
    Page int    `form:"page"`
    Size int    `form:"size"`
    Name string `form:"name"`
}
```

### 4. JSON 响应

| 场景 | 写法 |
|---|---|
| 200 | `c.JSON(http.StatusOK, data)` |
| 201 创建成功 | `c.JSON(http.StatusCreated, data)` |
| 400 参数错误 | `c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})` |
| 401 未登录 | `c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})` |
| 403 无权限 | `c.JSON(http.StatusForbidden, gin.H{"error": "没有权限"})` |
| 404 不存在 | `c.JSON(http.StatusNotFound, gin.H{"error": "资源不存在"})` |
| 409 冲突 | `c.JSON(http.StatusConflict, gin.H{"error": "数据已存在"})` |
| 500 内部错误 | `c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})` |
| 204 无内容 | `c.Status(http.StatusNoContent)` |
| 中止请求并响应 | `c.AbortWithStatusJSON(statusCode, response)` |

统一响应结构：

```go
c.JSON(http.StatusOK, gin.H{
    "code":    0,
    "message": "ok",
    "data":    data,
})
```

### 5. 中间件与上下文

```go
func AuthMiddleware() gin.HandlerFunc {
    return func(c *gin.Context) {
        // 前置处理
        c.Next()
        // 后置处理
    }
}
```

在 `gin.Context` 中传递数据：

```go
c.Set("userID", uint(1))
value, exists := c.Get("userID")
userID := value.(uint)
```

鉴权失败时：

```go
c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
return
```

## 二、GORM 基础

### 1. 连接、迁移与模型标签

| 功能 | 写法 |
|---|---|
| 连接 MySQL | `db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})` |
| 自动迁移 | `db.AutoMigrate(&User{})` |
| 打印并执行 SQL | `db.Debug().First(&user, id)` |
| 受影响行数 | `result.RowsAffected` |
| 原生查询 | `db.Raw("SELECT * FROM users WHERE id = ?", id).Scan(&users)` |
| 原生增删改 | `db.Exec("UPDATE users SET name = ? WHERE id = ?", name, id)` |

模型示例：

```go
type User struct {
    ID        uint           `gorm:"primaryKey" json:"id"`
    Name      string         `gorm:"size:64;not null" json:"name"`
    Email     string         `gorm:"size:128;uniqueIndex" json:"email"`
    Status    string         `gorm:"size:20;default:active;index" json:"status"`
    Password  string         `gorm:"size:255" json:"-"`
    CreatedAt time.Time      `json:"created_at"`
    UpdatedAt time.Time      `json:"updated_at"`
    DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}
```

常用标签：

| 标签 | 作用 |
|---|---|
| `primaryKey` | 主键 |
| `size:64` | 字段长度 |
| `not null` | 不允许 NULL |
| `uniqueIndex` | 唯一索引 |
| `index` | 普通索引 |
| `default:active` | 默认值 |
| `autoCreateTime` | 自动创建时间 |
| `autoUpdateTime` | 自动更新时间 |
| `json:"-"` | JSON 响应中忽略 |
| `gorm:"-"` | 不映射到数据库字段 |

默认约定：`User` 对应 `users` 表，`Post` 对应 `posts` 表，`ID` 为主键。

### 2. 新增

| 功能 | 写法 |
|---|---|
| 创建一条 | `err := db.Create(&user).Error` |
| 批量创建 | `err := db.Create(&users).Error` |
| 指定字段 | `db.Select("Name", "Email").Create(&user)` |
| 忽略字段 | `db.Omit("Status").Create(&user)` |

创建成功后，自增主键会写回 `user.ID`。

### 3. 查询

| 功能 | 写法 |
|---|---|
| 按主键查询单条 | `err := db.First(&user, id).Error` |
| 查询第一条 | `db.First(&user)` |
| 查询最后一条 | `db.Last(&user)` |
| 不排序取一条 | `db.Take(&user)` |
| 查询全部 | `err := db.Find(&users).Error` |
| 条件查询单条 | `db.Where("email = ?", email).First(&user)` |
| 条件查询多条 | `db.Where("status = ?", "active").Find(&users)` |
| 多条件查询 | `db.Where("status = ? AND age >= ?", "active", 18).Find(&users)` |
| 结构体条件 | `db.Where(&User{Status: "active"}).Find(&users)` |
| Map 条件 | `db.Where(map[string]any{"status": "active"}).Find(&users)` |
| OR 条件 | `db.Where("name = ?", name).Or("email = ?", email).Find(&users)` |
| 排序 | `db.Order("id DESC").Find(&users)` |
| 限制数量 | `db.Limit(10).Find(&users)` |
| 跳过记录 | `db.Offset(20).Find(&users)` |
| 指定查询字段 | `db.Select("id", "name", "email").Find(&users)` |
| 统计总数 | `db.Model(&User{}).Count(&total)` |

注意：

- `First` 查不到时返回 `gorm.ErrRecordNotFound`。
- `Find` 查不到时不返回错误，结果为空切片。
- 结构体作为查询条件时，零值字段默认会被忽略；需要按零值查询时可使用 Map。

`Find(&articles)` 执行的是 `SELECT` 查询，会把数据库结果填充到 Go 内存中的切片，不是向数据库插入数据；`Create` 才执行 `INSERT`。这里传 `&articles` 是为了让 GORM 能修改切片的长度和内容。

查询列表前常见的初始化方式：

```go
articles := make([]Article, 0)
```

它表示创建一个非 `nil` 的空切片，初始长度为 `0`，等价于 `articles := []Article{}`。这样无数据时通常能返回 `[]`，而不是 `null`：

```json
{"list": []}
```

`var articles []Article` 声明的是 `nil` 切片，没有数据时 JSON 通常会序列化为 `null`。

处理记录不存在：

```go
err := db.First(&user, id).Error
if errors.Is(err, gorm.ErrRecordNotFound) {
    c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
    return
}
if err != nil {
    c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
    return
}
```

### 4. 更新

| 功能 | 写法 | 说明 |
|---|---|---|
| 保存整个对象 | `db.Save(&user)` | 更新所有字段，包括零值 |
| 更新单个字段 | `db.Model(&user).Update("name", name)` | 常用 |
| Map 更新多个字段 | `db.Model(&user).Updates(map[string]any{"name": name, "age": age})` | 会更新零值 |
| 结构体更新多个字段 | `db.Model(&user).Updates(User{Name: name, Age: age})` | 零值默认不更新 |
| 按条件更新 | `db.Model(&User{}).Where("id = ?", id).Update("status", "disabled")` | 可批量更新 |
| 字段自增 | `db.Model(&user).Update("age", gorm.Expr("age + ?", 1))` | 使用数据库表达式 |

结构体更新不会更新零值。需要更新 `0`、`false`、空字符串时，使用 Map：

```go
db.Model(&user).Updates(map[string]any{
    "name":  req.Name,
    "email": req.Email,
    "age":   req.Age,
})
```

或使用 `Select` 明确指定字段：

```go
db.Model(&user).Select("Name", "Email", "Age").Updates(req)
```

### 5. 删除

| 功能 | 写法 |
|---|---|
| 按主键删除 | `db.Delete(&User{}, id)` |
| 删除已查询对象 | `db.Delete(&user)` |
| 按条件删除 | `db.Where("status = ?", "disabled").Delete(&User{})` |
| 按多个主键删除 | `db.Delete(&User{}, []uint{1, 2, 3})` |

检查记录是否存在：

```go
result := db.Delete(&User{}, id)
if result.Error != nil {
    // 返回 500
    return
}
if result.RowsAffected == 0 {
    // 返回 404
}
```

模型包含 `gorm.DeletedAt` 时，`Delete` 默认执行软删除，普通查询会自动排除已删除记录。

### 6. 分页与搜索

```go
page := 1
size := 10
offset := (page - 1) * size

var users []User
var total int64

countQuery := db.Model(&User{})
listQuery := db.Model(&User{})

if name != "" {
    countQuery = countQuery.Where("name LIKE ?", "%"+name+"%")
    listQuery = listQuery.Where("name LIKE ?", "%"+name+"%")
}

if err := countQuery.Count(&total).Error; err != nil {
    // 处理错误
}

if err := listQuery.
    Order("id DESC").
    Offset(offset).
    Limit(size).
    Find(&users).Error; err != nil {
    // 处理错误
}
```

分页公式：

```text
offset = (page - 1) * size
```

`countQuery` 和 `listQuery` 的筛选条件必须一致，但用途不同：

- `countQuery` 只负责统计符合条件的总记录数，不受 `Offset`、`Limit` 影响。
- `listQuery` 负责排序、跳过指定数量并查询当前页数据。
- 分开使用可以避免分页状态干扰 `COUNT`；通常仍会执行两次 SQL。
- `total` 是符合筛选条件的总记录数，不是当前页的记录数。
- 页码超出范围时通常返回空列表，而不是报错。

排序字段如果由前端传入，必须使用白名单，不能直接拼接用户输入。

### 7. 事务

事务（Transaction）把多个数据库操作组成一个整体：**要么全部成功，要么全部撤销**。

例如转账需要先从 A 账户扣钱，再给 B 账户加钱。如果第二步失败，第一步也应该撤销。

事务的基本过程：

```text
BEGIN：开启事务
COMMIT：全部成功，提交事务，修改生效
ROLLBACK：发生错误，回滚事务，撤销事务内的修改
```

GORM 可以使用 `db.Transaction` 自动完成提交或回滚：

```go
err := db.Transaction(func(tx *gorm.DB) error {
    if err := tx.Create(&user).Error; err != nil {
        return err
    }

    profile.UserID = user.ID
    if err := tx.Create(&profile).Error; err != nil {
        return err
    }

    return nil
})
```

规则：

- 回调返回 `nil`：提交事务。
- 回调返回 `error`：回滚事务。
- 事务内使用 `tx`，不要继续使用外层 `db`。
- 单条写入通常不需要显式事务；多个写入需要保持一致时更适合使用事务。

创建用户后，GORM 会把自增主键写回 `user.ID`，因此随后可以设置 `profile.UserID = user.ID`。如果资料创建失败，前面已经插入的用户也会回滚。

当前项目还提供了 `simulate_failure` 开关，用于演示主动失败：

```go
if req.SimulateFailure {
    return errors.New("模拟后续处理失败")
}
return nil
```

`SimulateFailure` 不是 Gin、GORM 或 Go 的特殊关键字，而是自定义的 bool 请求字段。设为 `true` 时，即使用户和资料已经执行插入，事务也会因为返回错误而全部回滚；不传时默认是 `false`，事务正常提交。

正常创建请求：

```json
{
  "name": "事务用户",
  "email": "tx@example.com",
  "introduction": "学习 GORM 事务"
}
```

模拟回滚请求：

```json
{
  "name": "回滚用户",
  "email": "rollback@example.com",
  "introduction": "测试事务回滚",
  "simulate_failure": true
}
```

预期结果：

- 正常请求返回 `201`，用户和资料都保留。
- 模拟失败请求返回 `500`，本次插入的用户和资料都不保留。
- 回滚后自增 ID 仍可能出现跳号，这是数据库自增计数机制导致的，不代表数据没有回滚。

### 8. 关联查询与 Preload

当前项目使用 `Article` 表示文章模型，避免与 HTTP 的 `POST` 请求方法混淆。文章与用户的关联声明：

```go
type Article struct {
    ID      uint   `gorm:"primaryKey" json:"id"`
    UserID  uint   `gorm:"not null;index" json:"user_id"`
    Title   string `gorm:"size:128;not null" json:"title"`
    Content string `gorm:"type:text;not null" json:"content"`
    User    User   `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"user"`
}
```

字段和标签说明：

- `UserID`：文章表中的外键字段，表示作者 ID。
- `gorm:"index"`：为 `user_id` 建立普通索引，加快按用户查询文章。
- `User`：Go 结构体中的关联字段，用于承载作者数据，不是文章表中的普通列。
- `foreignKey:UserID`：表示通过 `articles.user_id` 关联 `users.id`。
- `OnDelete:CASCADE`：删除用户时，由数据库级联删除该用户的文章。

`Profile` 中的 `UserID` 使用 `uniqueIndex`，表示一个用户最多有一条资料。目前 `Profile` 没有声明 `User` 关联和级联删除约束，因此删除用户时资料不会自动级联删除。

常用关联查询：

| 功能 | 写法 |
|---|---|
| 查询文章并预加载作者 | `db.Preload("User").Find(&articles)` |
| 查询用户并预加载文章 | `db.Preload("Articles").First(&user, id)` |
| 查询某用户的文章 | `db.Where("user_id = ?", userID).Find(&articles)` |

`Preload("User")` 的主要作用是：**查询文章时，把关联的作者数据也查询出来，并填充到 `Article.User` 字段。**

大致过程：

1. 查询文章列表；
2. 收集文章中的 `user_id`；
3. 批量查询对应作者；
4. 将作者信息填充到每篇文章的 `User` 字段。

`"User"` 是 Go 结构体字段名，不是 JSON 字段名 `"user"`，也不是表名 `users`。

如果不使用 `Preload("User")`，文章的 `User` 字段通常不会被填充，可能返回零值。若在遍历文章时逐篇查询作者，则可能产生 N+1 查询：

```text
1 次文章查询 + N 次作者查询
```

使用 `Preload` 批量加载后，通常可以减少为：

```text
1 次文章查询 + 1 次作者查询
```

### 9. 当前项目练习验收状态

| 能力 | 当前代码 | 验收前还需确认 |
|---|---|---|
| 分页 | `listUsers` 支持 `page`、`size`、`name`、`total` | 总数、当前页、搜索和分页边界正确 |
| 关联查询 | `Article.User`、`Preload("User")`、按 `user_id` 筛选 | 文章响应包含作者，按用户筛选正确 |
| 事务 | `createUserWithProfile` 和 `simulate_failure` | 正常提交，失败时用户和资料均回滚 |

代码已经通过 `gofmt` 和 `go test ./...`，但尚未连接 MySQL 做真实 HTTP 和 SQL 验证，因此学习计划中的“GORM 实现事务、关联查询、分页”暂未勾选。**代码编写完成不等于项目验收完成。**

## 三、HTTP 状态码选择

| 状态码 | 场景 |
|---|---|
| 200 | 查询、更新成功 |
| 201 | 创建成功 |
| 204 | 删除成功且无响应体 |
| 400 | 参数格式或校验失败 |
| 401 | 未登录、Token 无效 |
| 403 | 已登录但无权限 |
| 404 | 用户或文章不存在 |
| 409 | 邮箱重复等资源冲突 |
| 500 | 数据库错误或服务器内部错误 |

## 四、请求处理主线

```text
c.Param / c.Query / ShouldBindJSON
        ↓
参数校验
        ↓
db.Create / First / Find / Updates / Delete
        ↓
处理 error 和 RowsAffected
        ↓
c.JSON 返回响应
```
