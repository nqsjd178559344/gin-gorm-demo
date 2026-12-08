# Go Worker Pool 实现并发任务执行

> 对应学习计划验收项：**Go Worker Pool 实现并发任务执行**。  
> 同时整理：**Context 任务超时和取消、失败重试、幂等、goroutine、channel、`<-`、Mutex** 等基础概念。  
> 当前实现是单进程内存版，适合学习原理，不是可直接上线的生产级任务系统。

## 一、先用一句话理解这套代码

**Gin 负责接收 HTTP 请求，TaskManager 负责登记和管理任务，channel 负责排队，Worker 负责在后台执行任务，Mutex 保护共享数据，Context 负责超时和取消，重试逻辑负责失败后再次执行。**

这里的 **Worker 不是进程，而是 goroutine**。

例如：

```go
taskManager := NewTaskManager(3)
```

表示启动 3 个 Worker，也就是 3 个不断从任务队列中取任务的 goroutine。

---

## 二、这个任务系统到底在做什么？

项目原本已有用户、文章等 Gin + GORM + MySQL 接口。这次新增的是一套模拟后台任务系统，提供 3 个 HTTP 接口：

| 方法 | 路径 | 作用 |
|---|---|---|
| `POST` | `/tasks` | 提交任务 |
| `GET` | `/tasks/:id` | 查询任务 |
| `POST` | `/tasks/:id/cancel` | 取消未结束的任务 |

它模拟的真实场景是：

1. 用户提交一个耗时任务；
2. 服务器先创建任务并返回任务 ID；
3. 后台 Worker 慢慢执行；
4. 用户通过任务 ID 查询状态；
5. 如果任务失败，可以按配置重试；
6. 如果任务超时或用户取消，就停止执行；
7. 相同幂等键重复提交时，返回原来的任务，不重复创建。

当前的“业务工作”是模拟的：

- `work_ms`：模拟每次执行耗时多少毫秒；
- `fail_times`：前几次执行固定失败；
- `max_retries`：失败后最多重试几次；
- `timeout_ms`：整个任务最多允许持续多久。

它并没有真正处理车辆数据、生成文件或操作数据库。

---

## 三、同步、异步和任务队列

### 1. 同步处理

同步处理时，客户端必须一直等待服务器完成全部工作：

```text
客户端请求
   -> 服务器执行耗时任务
   -> 任务完成
   -> 服务器返回响应
```

问题是任务越久，请求等待越久，还可能导致客户端超时。

### 2. 异步处理

异步处理时，服务器先接受任务：

```text
客户端提交任务
   -> 服务器登记任务
   -> 把任务 ID 放入队列
   -> 立即返回任务 ID

后台 Worker
   -> 从队列取任务
   -> 执行任务
   -> 更新任务状态

客户端
   -> 根据任务 ID 查询进度和结果
```

类似餐厅点餐：

- 同步：站在柜台一直等餐做好；
- 异步：拿到取餐号，先做别的事，之后凭取餐号取餐。

### 3. 当前代码的整体结构

```text
POST /tasks
    |
    v
TaskHandler.createTask
    |
    v
TaskManager.Submit
    |
    +--> tasks map：保存任务状态
    +--> byIdempotency map：幂等键对应任务 ID
    +--> jobs channel：保存待执行的任务 ID
    |
    v
+----------------------------+
| jobs: task-1, task-2, ...  |
+----------------------------+
    |
    +--> Worker 1 -> process(task)
    +--> Worker 2 -> process(task)
    +--> Worker 3 -> process(task)
    |
    v
更新任务状态、执行次数、错误和结果
    |
    v
GET /tasks/:id 查询最新状态
```

---

## 四、代码文件分别负责什么？

| 文件 | 职责 |
|---|---|
| `main.go` | 连接 MySQL、创建 TaskManager、注册路由、启动 HTTP 服务 |
| `task_handler.go` | 解析 HTTP 请求、调用 TaskManager、返回 JSON 和状态码 |
| `task_manager.go` | 队列、Worker、任务状态、Context、重试、幂等和并发控制 |
| `task_manager_test.go` | 在不依赖 MySQL 的情况下测试重试、超时、取消和幂等 |

启动任务管理器的位置在 `main.go`：

```go
taskManager := NewTaskManager(3)
defer taskManager.Stop()
```

注册路由的位置在 `task_handler.go`：

```go
func registerTaskRoutes(r *gin.Engine, manager *TaskManager) {
    h := &TaskHandler{manager: manager}
    r.POST("/tasks", h.createTask)
    r.GET("/tasks/:id", h.getTask)
    r.POST("/tasks/:id/cancel", h.cancelTask)
}
```

`TaskHandler` 本身不执行任务，它只负责 HTTP 层和任务管理器之间的转换。

---

## 五、先补这些 Go 基础语法

### 1. `package main` 和 `func main()`

`package main` 表示这是一个可以直接运行的程序。

`func main()` 是程序入口，程序从这里开始执行。

### 2. 变量和 `:=`

```go
now := time.Now()
```

`:=` 表示声明新变量，并由 Go 自动推断类型。

### 3. `struct` 结构体

结构体把多个相关字段放在一起：

```go
type Task struct {
    ID     string
    Status TaskStatus
}
```

JSON 标签决定字段返回给前端时的名字：

```go
ID string `json:"id"`
```

表示 Go 字段叫 `ID`，JSON 字段叫 `id`。

`omitempty` 表示字段为空时不出现在 JSON 中：

```go
Result string `json:"result,omitempty"`
```

### 4. 函数和方法

普通函数：

```go
func NewTaskManager(workers int) *TaskManager
```

表示接收一个整数，返回一个 `*TaskManager`。

方法：

```go
func (m *TaskManager) Get(id string) (Task, error)
```

表示 `Get` 属于 `TaskManager`。其中 `m` 代表当前任务管理器对象，类似其他语言中的 `this` 或 `self`。

### 5. 指针 `*` 和 `&`

`*TaskManager` 表示指向 `TaskManager` 的指针。

现阶段可以先理解为：

> 多个地方使用同一个 TaskManager 对象，而不是各自复制一份。

例如 HTTP Handler 和 Worker 必须共享同一个任务 map 和队列，所以它们持有同一个管理器指针。

`&TaskHandler{manager: manager}` 表示创建一个 `TaskHandler`，并取得它的地址。

### 6. `map` 键值对

```go
tasks map[string]*taskEntry
```

表示：

- 键是任务 ID，例如 `task-1`；
- 值是该任务对应的信息。

```go
byIdempotency map[string]string
```

表示：

```text
幂等键 -> 任务 ID
```

例如：

```text
demo-001 -> task-1
```

### 7. `entry, ok := m.tasks[id]` 是什么意思？

这是 map 的“逗号 ok”写法：

```go
entry, ok := m.tasks[id]
```

- `ok == true`：找到了这个键；
- `ok == false`：没有找到。

因此查询不存在的任务时，可以返回 `ErrTaskNotFound`。

### 8. `error` 和 `nil`

Go 常用最后一个返回值表示错误：

```go
task, err := manager.Get(id)
if err != nil {
    // 处理错误
}
```

- `nil` 表示空；
- `err == nil` 表示没有错误；
- `err != nil` 表示发生错误。

`errors.Is(err, ErrTaskNotFound)` 用来判断错误是否属于某一类。

### 9. `defer`

```go
defer taskManager.Stop()
```

表示在当前函数返回前执行 `taskManager.Stop()`。

这里用于服务退出时通知 Worker 停止并等待它们退出。

---

## 六、goroutine 是什么？

### 1. 进程、线程、goroutine

| 概念 | 简单理解 |
|---|---|
| 进程 | 一个运行中的程序，例如启动后的服务程序 |
| 线程 | 操作系统调度的执行单元，同一进程的线程共享进程资源 |
| goroutine | Go 运行时管理的轻量级执行单元，不直接等于操作系统线程 |

一个 Go 进程中可以有很多 goroutine。Go 运行时会把它们调度到操作系统线程上执行。

### 2. `go` 关键字

```go
go m.worker()
```

表示启动一个新的 goroutine 执行 `m.worker()`，当前代码不等待它执行完，而是继续向下运行。

注意：如果 `main` 函数直接结束，整个程序会退出，后台 goroutine 也会停止。因此服务需要持续运行，或者使用 `WaitGroup` 等待后台工作结束。

### 3. 当前的 3 个 Worker

`NewTaskManager` 中：

```go
for i := 0; i < workers; i++ {
    m.wg.Add(1)
    go m.worker()
}
```

如果 `workers == 3`，就启动 3 个 Worker goroutine。

Worker Pool 的核心是：

> 提前创建固定数量的 Worker，让它们反复处理任务，而不是每来一个任务就创建一个 goroutine。

这样可以限制同时执行的任务数量，避免短时间内创建过多 goroutine，把 CPU、内存或数据库压垮。

### 4. `sync.WaitGroup`

WaitGroup 用来等待一组 goroutine 结束：

- `Add(1)`：增加一个等待计数；
- `Done()`：当前 goroutine 完成，计数减 1；
- `Wait()`：等待计数变成 0。

当前 `Stop()`：

```go
m.cancel()
m.wg.Wait()
```

先通知 Worker 退出，再等待所有 Worker 真正结束。

---

## 七、channel 和 `<-` 是什么？

### 1. channel 是传递数据的管道

channel 是 Go 中用于在 goroutine 之间传递数据的类型。

```text
发送方 ----> channel ----> 接收方
```

### 2. `<-` 的两种方向

发送数据：

```go
ch <- 42
```

表示把 `42` 发送到 `ch`。

接收数据：

```go
x := <-ch
```

表示从 `ch` 取出一个值并赋给 `x`。

只等待信号、不使用接收到的值时：

```go
<-ctx.Done()
```

表示从 channel 接收一个信号，值直接丢弃。

如果以后看到带方向的 channel 类型：

| 写法 | 含义 |
|---|---|
| `chan int` | 可以发送，也可以接收 |
| `chan<- int` | 只能发送 |
| `<-chan int` | 只能接收 |

### 3. 一个最小例子

```go
package main

import "fmt"

func main() {
    ch := make(chan int, 1)

    ch <- 42
    x := <-ch

    fmt.Println(x)
}
```

执行顺序：

1. 创建容量为 1 的 `int` channel；
2. 把 `42` 放进去；
3. 取出 `42`；
4. 打印。

### 4. channel 会阻塞

“阻塞”就是停在原地等待。

- 空 channel 没有数据时，接收方会等待；
- 无缓冲 channel 发送数据时，需要等待接收方；
- 有缓冲 channel 满了以后，发送方会等待；
- 有缓冲 channel 空了以后，接收方会等待。

当前队列：

```go
jobs: make(chan string, 100)
```

表示最多暂存 100 个任务 ID。

- 3 个 Worker 都在忙时，新任务可以先排队；
- 队列满后，`m.jobs <- id` 会等待；
- 这会降低 HTTP 提交速度，形成背压。

### 5. channel 关闭后也能作为取消信号

`ctx.Done()` 返回的 channel 在 Context 被取消或超时时会关闭。

从一个已经关闭的 channel 接收数据会立即返回，因此：

```go
<-ctx.Done()
```

可以用来等待“取消信号已经发生”。

### 6. `select` 同时等待多个 channel

```go
select {
case <-ctx.Done():
    return ctx.Err()
case <-timer.C:
}
```

表示同时等待：

- Context 被取消或超时；
- 计时器到期。

哪个先发生，就执行哪个分支。

因此 `work_ms=5000` 不代表必须等满 5 秒：如果 50 毫秒后超时，`ctx.Done()` 会先发生，任务可以立刻停止等待。

---

## 八、为什么需要 Mutex？

多个 goroutine 会同时访问 `tasks` map：

- HTTP 提交任务；
- 查询接口读取任务；
- Worker 更新状态；
- 取消接口修改任务。

普通 Go map 不支持多个 goroutine 同时读写，因此需要：

```go
m.mu.Lock()
// 安全地读写共享数据
m.mu.Unlock()
```

`sync.Mutex` 可以理解为一把锁：

- 同一时刻只允许一个 goroutine 进入临界区；
- 其他 goroutine 等待解锁；
- 从而避免数据竞争。

当前代码只在操作 map 时短暂加锁，不会在整个耗时任务执行期间一直持锁。

任务 ID 使用：

```go
nextID atomic.Uint64
```

原子递增生成，保证多个请求同时提交时也能得到不同 ID。

---

## 九、Context 如何实现超时和取消？

### 1. Context 的常见用途

Go 的 `context` 主要用于：

- 取消操作；
- 设置超时；
- 在多个 goroutine 之间传递结束信号。

常用函数：

```go
ctx, cancel := context.WithCancel(parentCtx)
ctx, cancel := context.WithTimeout(parentCtx, duration)
```

常用方法：

| 方法 | 作用 |
|---|---|
| `ctx.Done()` | 返回一个 channel，取消或超时时关闭 |
| `ctx.Err()` | 查看结束原因 |
| `cancel()` | 主动取消 |

常见错误：

- `context.Canceled`：被主动取消；
- `context.DeadlineExceeded`：超过截止时间。

### 2. 当前有两层 Context

管理器级 Context：

```go
ctx, cancel := context.WithCancel(context.Background())
```

用于停止整个任务管理器。

任务级 Context：

```go
ctx, cancel := context.WithTimeout(
    m.ctx,
    time.Duration(input.TimeoutMS)*time.Millisecond,
)
```

用于控制单个任务。

任务级 Context 的父 Context 是管理器 Context，所以管理器停止时，所有任务也会收到取消信号。

### 3. 超时从什么时候开始？

当前任务 Context 在 `Submit` 创建任务时就开始计时，因此超时时间包含：

- 在队列中等待的时间；
- 实际执行时间；
- 失败后的重试等待时间。

如果任务排队很久，即使还没开始执行，也可能已经超时。

### 4. 为什么任务结束后还要调用 `cancel()`？

任务成功、失败或取消后调用 `cancel()`，可以释放 Context 关联的定时器等资源。

这不代表任务一定被标记为 `canceled`。最终状态由 `finish` 传入的参数决定。

---

## 十、TaskManager 中各字段的含义

| 字段 | 含义 |
|---|---|
| `mu` | 保护任务 map 和幂等 map 的互斥锁 |
| `tasks` | 任务 ID 到任务条目的映射 |
| `byIdempotency` | 幂等键到任务 ID 的映射 |
| `jobs` | 待执行任务 ID 的缓冲 channel |
| `nextID` | 原子递增的任务编号 |
| `ctx` | 整个管理器的 Context |
| `cancel` | 取消整个管理器 |
| `wg` | 等待所有 Worker 退出 |

每个 `taskEntry` 包含：

```go
type taskEntry struct {
    task   Task
    ctx    context.Context
    cancel context.CancelFunc
}
```

- `task`：对外展示和内部更新的任务数据；
- `ctx`：该任务的 Context；
- `cancel`：取消该任务的函数。

---

## 十一、任务状态和生命周期

状态定义：

| 状态 | 含义 |
|---|---|
| `pending` | 已创建，等待 Worker 执行 |
| `running` | 已被 Worker 取出，正在执行或重试 |
| `succeeded` | 执行成功 |
| `failed` | 重试次数用完仍失败，或者执行超时 |
| `canceled` | 被用户取消，或被管理器停止 |

状态变化可以简化为：

```text
pending -> running -> succeeded
   |          |-----> failed
   |          |-----> canceled
   |
   +----------------> canceled
```

`succeeded`、`failed`、`canceled` 都是终态。

终态意味着：

- 不再继续重试；
- 不能再次取消；
- 不能被 Worker 重复结束；
- `done` channel 只会关闭一次。

`Task` 中几个重要字段：

| 字段 | 含义 |
|---|---|
| `ID` | 任务编号 |
| `IdempotencyKey` | 幂等键 |
| `Payload` | 模拟任务参数 |
| `Status` | 当前状态 |
| `Attempts` | 已经开始第几次执行 |
| `MaxRetries` | 首次执行之外，最多重试几次 |
| `Result` | 成功结果 |
| `LastError` | 最近一次错误或取消原因 |
| `CreatedAt` | 创建时间 |
| `StartedAt` | 第一次开始执行时间 |
| `FinishedAt` | 结束时间 |

`done` 字段不会返回给前端，主要用于单元测试等待任务进入终态。

---

## 十二、Submit 提交任务的完整流程

`Submit` 主要做以下事情：

1. 校验幂等键和数值参数；
2. 如果 `timeout_ms == 0`，使用默认值 5000 毫秒；
3. 加锁检查幂等键是否已经存在；
4. 如果已存在，直接返回原任务，`created=false`；
5. 检查管理器是否已经停止；
6. 生成任务 ID；
7. 创建任务级超时 Context；
8. 创建 `pending` 状态的任务；
9. 写入 `tasks` 和 `byIdempotency`；
10. 解锁；
11. 将任务 ID 发送到 `jobs`；
12. 返回任务和 `created=true`。

为什么先保存任务，再发送到队列？

因为 Worker 从 channel 只拿到任务 ID，还需要根据 ID 到 map 中查找完整任务和 Context。

如果队列已满，第 11 步可能等待。此时任务已经存在于 map 中，客户端如果查询，可能看到它一直是 `pending`。

---

## 十三、Worker 是如何循环工作的？

简化逻辑：

```text
for {
    select {
    case 管理器 Context 结束:
        退出 Worker
    case 收到任务 ID:
        执行 process(任务 ID)
    }
}
```

注意：`process` 是同步调用。

因此一个 Worker 同一时间只处理一个任务。只有当前任务成功、失败或取消后，它才会回去取下一个任务。

如果一个任务正在重试等待中，这个 Worker 也仍然被该任务占用。

---

## 十四、失败重试和指数退避

### 1. 总执行次数

```go
maxAttempts := config.MaxRetries + 1
```

因为 `MaxRetries` 不包含第一次执行：

| `max_retries` | 最多执行次数 |
|---|---|
| `0` | 1 次 |
| `1` | 2 次 |
| `2` | 3 次 |
| `5` | 6 次 |

### 2. 每次执行的流程

```text
检查 Context 是否已结束
    |
    v
标记 running，attempts 增加
    |
    v
执行 simulateWork
    |
    +--> 成功：标记 succeeded，结束
    |
    +--> 失败且 Context 已结束：按超时或取消处理，结束
    |
    +--> 普通失败：记录 LastError
             |
             +--> 还有重试次数：等待一段时间，再试
             |
             +--> 没有重试次数：标记 failed，结束
```

### 3. 指数退避

当前重试等待时间大致为：

| 第几次失败后 | 等待时间 |
|---|---|
| 第 1 次 | 100ms |
| 第 2 次 | 200ms |
| 第 3 次 | 400ms |
| 第 4 次及以后 | 最多 1 秒 |

失败后不立刻重试，而是逐渐拉长等待时间，避免在下游服务异常时继续高频冲击。

### 4. 超时和取消后不再重试

如果失败原因是 Context 已结束，代码会直接结束任务，不会进入下一次重试。

超时状态是 `failed`，错误为“任务执行超时”；用户取消状态是 `canceled`。

---

## 十五、用户取消任务的处理顺序

`Cancel` 的关键顺序是：

1. 根据 ID 查找任务；
2. 如果不存在，返回 `ErrTaskNotFound`；
3. 如果已经是终态，返回 `ErrTaskFinished`；
4. 先把任务状态改为 `canceled`；
5. 写入结束时间并关闭 `done`；
6. 解锁；
7. 调用任务的 `cancel()`，通知 Worker 停止。

为什么必须先改状态，再调用 `cancel()`？

因为 Worker 也可能同时结束任务。先把任务标记为终态后，Worker 的 `finish` 会发现任务已经结束，不会再把 `canceled` 覆盖成 `failed` 或 `succeeded`。

如果任务还在队列中排队，取消后它可能仍留在 channel 里。Worker 之后取出它时，发现已经是终态，就会直接跳过。

---

## 十六、幂等是如何实现的？

幂等指：

> 同一个操作执行一次和执行多次，最终效果相同，不会重复创建或重复执行。

当前流程：

```text
第一次提交 demo-001
    -> 创建 task-1
    -> 保存 demo-001 -> task-1
    -> 入队执行

第二次提交 demo-001
    -> 找到已有映射
    -> 返回 task-1
    -> created=false
    -> 不再入队
```

HTTP 层的区别：

- 新任务：`202 Accepted`，`created=true`；
- 相同幂等键：`200 OK`，`created=false`。

当前实现的限制：

- 只检查幂等键，不检查 `payload` 和其他参数是否一致；
- 不校验同一个键的请求内容是否被篡改；
- 幂等记录和任务数据都在内存中，服务重启后丢失；
- 只在单个进程内有效，多个服务实例之间无法共享。

真实业务除了“返回同一个任务”，还要保证任务内部的数据库写入、文件生成等操作不会重复产生业务数据。

---

## 十七、用一个例子串起来

提交：

```json
{
  "idempotency_key": "demo-001",
  "payload": "vehicle-data-001",
  "work_ms": 200,
  "fail_times": 1,
  "max_retries": 2,
  "timeout_ms": 3000
}
```

参数含义：

- 幂等键是 `demo-001`；
- 每次模拟工作 200ms；
- 第 1 次执行失败；
- 最多重试 2 次，也就是总共最多执行 3 次；
- 从提交开始，整个任务最多持续 3000ms。

可能的执行时间线：

```text
提交任务
  -> pending
  -> Worker 取出，running，attempts=1
  -> 等待约 200ms
  -> 第 1 次模拟失败
  -> 记录错误，等待约 100ms
  -> 第 2 次执行，attempts=2
  -> 等待约 200ms
  -> 第 2 次成功
  -> succeeded，清空 LastError，写入 Result
```

最终：

- `status = succeeded`；
- `attempts = 2`；
- `max_retries = 2`；
- `finished_at` 有值。

如果再次用 `demo-001` 提交，仍然返回同一个任务 ID，不会重新执行。

### 超时示例

```json
{
  "idempotency_key": "timeout-001",
  "payload": "timeout-demo",
  "work_ms": 1000,
  "max_retries": 2,
  "timeout_ms": 50
}
```

结果通常是：

- 约 50ms 后收到超时信号；
- 状态为 `failed`；
- `last_error` 包含“任务执行超时”；
- 不会重试。

### 取消示例

提交一个 `work_ms=5000`、`timeout_ms=10000` 的任务，等它进入 `running` 后调用：

```http
POST /tasks/task-1/cancel
```

任务会变成 `canceled`，Worker 不必等满 5 秒。

---

## 十八、常见 HTTP 响应状态码

| 状态码 | 当前场景 |
|---|---|
| `200 OK` | 查询成功、取消成功、命中已有幂等任务 |
| `202 Accepted` | 新任务已接受并进入队列 |
| `400 Bad Request` | JSON 格式错误、参数校验失败 |
| `404 Not Found` | 任务 ID 不存在 |
| `409 Conflict` | 任务已经结束，不能取消 |
| `500 Internal Server Error` | 其他未分类的服务器错误 |
| `503 Service Unavailable` | 任务管理器已经停止，不能接收新任务 |

---

## 十九、当前实现与真实项目的区别

当前版本主要用于学习，存在以下边界：

1. **任务和幂等记录都在内存中**，重启后全部丢失；
2. **只适用于单进程**，无法在多个服务实例之间共享；
3. **任务内容是模拟的**，没有执行真实业务；
4. **没有任务鉴权**，知道任务 ID 就可能查询或取消；
5. **没有持久化队列**，进程崩溃时未完成任务无法自动恢复；
6. **没有死信队列、监控指标、任务优先级和定时调度**；
7. 相同幂等键即使携带不同参数，也会返回原任务；
8. 队列满时提交请求会等待，生产系统通常还需要更明确的超时、限流和背压策略。

真实项目通常会使用成熟方案：

- 本地并发控制：`errgroup`、`ants`；
- Redis 分布式任务队列：Asynq、Machinery；
- PostgreSQL 持久化任务：River；
- RabbitMQ、Kafka 等消息系统；
- 多步骤、可恢复的长流程：Temporal。

这些方案能解决队列、重试、超时等通用问题，但**业务幂等通常仍需自己设计**，例如数据库唯一键、去重表或状态条件更新。

---

## 二十、建议的源码阅读顺序

不要从第一行硬读到最后一行，建议按下面顺序：

1. `main.go`
   - 找到 `NewTaskManager(3)` 和 `registerTaskRoutes`；
2. `task_handler.go`
   - 看 3 个路由分别对应哪个函数；
3. `task_manager.go` 的 `NewTaskManager`
   - 看 map、channel 和 3 个 Worker 如何创建；
4. `task_manager.go` 的 `Submit`
   - 看任务如何校验、去重、登记和入队；
5. `task_manager.go` 的 `worker`
   - 看 Worker 如何循环取任务；
6. `task_manager.go` 的 `process`
   - 看执行、失败、重试和最终状态；
7. `task_manager.go` 的 `finish`
   - 看终态如何被唯一地写入；
8. `task_manager.go` 的 `Cancel`
   - 看取消顺序和 Context 如何配合；
9. `task_manager_test.go`
   - 看测试如何等待任务结束并验证结果。

---

## 二十一、明天复习时的自测问题

尝试不看答案回答：

1. 这里的 Worker 是进程、线程还是 goroutine？
2. `go m.worker()` 做了什么？
3. `m.jobs <- id` 和 `id := <-m.jobs` 分别是什么意思？
4. 为什么 `jobs` 中只保存任务 ID，而不是完整 Task？
5. channel 为空或已满时分别会发生什么？
6. `select` 如何同时等待计时结束和取消信号？
7. 为什么 tasks map 需要 Mutex？
8. `context.WithTimeout` 的 `Done()` 什么时候关闭？
9. 超时从什么时候开始计算？是否包含排队和重试等待？
10. `max_retries=2` 最多执行几次？
11. 为什么超时或取消后不再重试？
12. 为什么取消时要先把状态改成 `canceled`，再调用 `cancel()`？
13. 相同幂等键第二次提交时会发生什么？
14. 服务重启后，当前任务还能查询吗？为什么？
15. 为什么这个内存版不能直接用于多实例生产环境？

如果前 8 个问题能讲清楚，就已经掌握了这段代码最重要的 Go 并发基础。

---

## 二十二、当前验收状态

代码已经通过：

- `gofmt`；
- `go test ./...`；
- `go test -count=5 ./...`；
- `go vet ./...`；
- `go build ./...`。

但尚未连接真实 MySQL 启动服务并完成 HTTP 联调，因此学习计划中的对应验收项暂时没有勾选。单元测试通过和真实接口验收是两件事。
