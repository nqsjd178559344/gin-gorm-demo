package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskSucceeded TaskStatus = "succeeded"
	TaskFailed    TaskStatus = "failed"
	TaskCanceled  TaskStatus = "canceled"
)

var (
	ErrTaskNotFound       = errors.New("任务不存在")
	ErrTaskFinished       = errors.New("任务已经结束")
	ErrTaskManagerStopped = errors.New("任务管理器已停止")
	ErrInvalidTaskInput   = errors.New("任务参数无效")
)

// Task 是对外返回的任务快照，done 只用于测试中等待任务结束。
type Task struct {
	ID             string     `json:"id"`
	IdempotencyKey string     `json:"idempotency_key"`
	Payload        string     `json:"payload"`
	Status         TaskStatus `json:"status"`
	Attempts       int        `json:"attempts"`
	MaxRetries     int        `json:"max_retries"`
	FailTimes      int        `json:"fail_times"`
	WorkMS         int64      `json:"work_ms"`
	TimeoutMS      int64      `json:"timeout_ms"`
	Result         string     `json:"result,omitempty"`
	LastError      string     `json:"last_error,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`

	done chan struct{}
}

type SubmitTaskInput struct {
	IdempotencyKey string
	Payload        string
	MaxRetries     int
	FailTimes      int
	WorkMS         int64
	TimeoutMS      int64
}

type taskEntry struct {
	task   Task
	ctx    context.Context
	cancel context.CancelFunc
}

// TaskManager 使用固定数量的 worker 从 jobs 队列领取任务。
type TaskManager struct {
	mu            sync.Mutex
	tasks         map[string]*taskEntry
	byIdempotency map[string]string
	jobs          chan string
	nextID        atomic.Uint64
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
}

func NewTaskManager(workers int) *TaskManager {
	if workers < 1 {
		workers = 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	m := &TaskManager{
		tasks:         make(map[string]*taskEntry),
		byIdempotency: make(map[string]string),
		jobs:          make(chan string, 100),
		ctx:           ctx,
		cancel:        cancel,
	}

	for i := 0; i < workers; i++ {
		m.wg.Add(1)
		go m.worker()
	}
	return m
}

// Submit 返回 created=false 时，表示命中了相同幂等键的已有任务。
func (m *TaskManager) Submit(input SubmitTaskInput) (Task, bool, error) {
	if input.IdempotencyKey == "" {
		return Task{}, false, fmt.Errorf("%w: idempotency_key 不能为空", ErrInvalidTaskInput)
	}
	if input.MaxRetries < 0 || input.FailTimes < 0 || input.WorkMS < 0 || input.TimeoutMS < 0 {
		return Task{}, false, fmt.Errorf("%w: 数值参数不能为负数", ErrInvalidTaskInput)
	}
	if input.TimeoutMS == 0 {
		input.TimeoutMS = 5000
	}

	m.mu.Lock()
	if id, ok := m.byIdempotency[input.IdempotencyKey]; ok {
		existing := m.tasks[id].task
		m.mu.Unlock()
		return existing, false, nil
	}

	select {
	case <-m.ctx.Done():
		m.mu.Unlock()
		return Task{}, false, ErrTaskManagerStopped
	default:
	}

	now := time.Now()
	id := fmt.Sprintf("task-%d", m.nextID.Add(1))
	ctx, cancel := context.WithTimeout(m.ctx, time.Duration(input.TimeoutMS)*time.Millisecond)
	entry := &taskEntry{
		task: Task{
			ID:             id,
			IdempotencyKey: input.IdempotencyKey,
			Payload:        input.Payload,
			Status:         TaskPending,
			MaxRetries:     input.MaxRetries,
			FailTimes:      input.FailTimes,
			WorkMS:         input.WorkMS,
			TimeoutMS:      input.TimeoutMS,
			CreatedAt:      now,
			UpdatedAt:      now,
			done:           make(chan struct{}),
		},
		ctx:    ctx,
		cancel: cancel,
	}
	m.tasks[id] = entry
	m.byIdempotency[input.IdempotencyKey] = id
	m.mu.Unlock()

	select {
	case m.jobs <- id:
	case <-m.ctx.Done():
		m.finish(id, TaskFailed, "任务管理器已停止", "")
		return Task{}, false, ErrTaskManagerStopped
	}

	m.mu.Lock()
	task := m.tasks[id].task
	m.mu.Unlock()
	return task, true, nil
}

func (m *TaskManager) Get(id string) (Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.tasks[id]
	if !ok {
		return Task{}, ErrTaskNotFound
	}
	return entry.task, nil
}

func (m *TaskManager) Cancel(id string) (Task, error) {
	m.mu.Lock()
	entry, ok := m.tasks[id]
	if !ok {
		m.mu.Unlock()
		return Task{}, ErrTaskNotFound
	}
	if isTerminal(entry.task.Status) {
		task := entry.task
		m.mu.Unlock()
		return task, ErrTaskFinished
	}

	now := time.Now()
	entry.task.Status = TaskCanceled
	entry.task.LastError = "用户取消任务"
	entry.task.UpdatedAt = now
	entry.task.FinishedAt = &now
	close(entry.task.done)
	task := entry.task
	cancel := entry.cancel
	m.mu.Unlock()

	// 先把状态改为 canceled，再取消 context，worker 就不会覆盖取消结果。
	cancel()
	return task, nil
}

// Stop 取消所有任务并等待 worker 退出。
func (m *TaskManager) Stop() {
	m.cancel()
	m.wg.Wait()
}

func (m *TaskManager) worker() {
	defer m.wg.Done()

	for {
		select {
		case <-m.ctx.Done():
			return
		case id := <-m.jobs:
			m.process(id)
		}
	}
}

func (m *TaskManager) process(id string) {
	m.mu.Lock()
	entry, ok := m.tasks[id]
	if !ok || isTerminal(entry.task.Status) {
		m.mu.Unlock()
		return
	}
	ctx := entry.ctx
	config := entry.task
	m.mu.Unlock()

	maxAttempts := config.MaxRetries + 1
	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			m.finishByContext(id, ctx)
			return
		}
		if !m.markAttempt(id, attempt) {
			return
		}

		err := simulateWork(ctx, config, attempt)
		if err == nil {
			m.finish(id, TaskSucceeded, "", fmt.Sprintf("任务 %q 处理完成", config.Payload))
			return
		}
		if ctx.Err() != nil {
			m.finishByContext(id, ctx)
			return
		}

		lastErr = err
		m.setLastError(id, err.Error())

		if attempt < maxAttempts {
			timer := time.NewTimer(retryBackoff(attempt))
			select {
			case <-ctx.Done():
				timer.Stop()
				m.finishByContext(id, ctx)
				return
			case <-timer.C:
			}
		}
	}

	m.finish(id, TaskFailed, fmt.Sprintf("任务失败：%v", lastErr), "")
}

func (m *TaskManager) markAttempt(id string, attempt int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.tasks[id]
	if !ok || isTerminal(entry.task.Status) {
		return false
	}

	now := time.Now()
	if entry.task.StartedAt == nil {
		entry.task.StartedAt = &now
	}
	entry.task.Status = TaskRunning
	entry.task.Attempts = attempt
	entry.task.UpdatedAt = now
	return true
}

func (m *TaskManager) setLastError(id, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.tasks[id]
	if !ok || isTerminal(entry.task.Status) {
		return
	}
	entry.task.LastError = message
	entry.task.UpdatedAt = time.Now()
}

func (m *TaskManager) finish(id string, status TaskStatus, lastError, result string) bool {
	m.mu.Lock()
	entry, ok := m.tasks[id]
	if !ok || isTerminal(entry.task.Status) {
		m.mu.Unlock()
		return false
	}

	now := time.Now()
	entry.task.Status = status
	entry.task.LastError = lastError
	entry.task.Result = result
	entry.task.UpdatedAt = now
	entry.task.FinishedAt = &now
	close(entry.task.done)
	cancel := entry.cancel
	m.mu.Unlock()

	// 释放 context 关联的定时器等资源。
	cancel()
	return true
}

func (m *TaskManager) finishByContext(id string, ctx context.Context) {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		m.finish(id, TaskFailed, "任务执行超时", "")
		return
	}
	m.finish(id, TaskCanceled, "任务已取消", "")
}

func simulateWork(ctx context.Context, task Task, attempt int) error {
	if task.WorkMS > 0 {
		timer := time.NewTimer(time.Duration(task.WorkMS) * time.Millisecond)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}

	// FailTimes 表示前几次执行固定失败，方便观察重试。
	if attempt <= task.FailTimes {
		return fmt.Errorf("模拟第 %d 次执行失败", attempt)
	}
	return nil
}

func retryBackoff(attempt int) time.Duration {
	delay := 100 * time.Millisecond * time.Duration(1<<(attempt-1))
	if delay > time.Second {
		return time.Second
	}
	return delay
}

func isTerminal(status TaskStatus) bool {
	return status == TaskSucceeded || status == TaskFailed || status == TaskCanceled
}
