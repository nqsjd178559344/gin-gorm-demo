package main

import (
	"strings"
	"testing"
	"time"
)

func newTestTaskManager(t *testing.T) *TaskManager {
	t.Helper()
	m := NewTaskManager(2)
	t.Cleanup(m.Stop)
	return m
}

func waitTaskTerminal(t *testing.T, m *TaskManager, id string) Task {
	t.Helper()

	task, err := m.Get(id)
	if err != nil {
		t.Fatalf("查询任务失败: %v", err)
	}

	select {
	case <-task.done:
	case <-time.After(3 * time.Second):
		t.Fatal("等待任务结束超时")
	}

	final, err := m.Get(id)
	if err != nil {
		t.Fatalf("查询最终任务失败: %v", err)
	}
	return final
}

func waitTaskRunning(t *testing.T, m *TaskManager, id string) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		task, err := m.Get(id)
		if err != nil {
			t.Fatalf("查询任务失败: %v", err)
		}
		if task.Status == TaskRunning {
			return
		}
		if isTerminal(task.Status) {
			t.Fatalf("任务已提前结束: %s", task.Status)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待任务进入 running 状态超时")
}

func TestTaskRetryEventuallySucceeds(t *testing.T) {
	m := newTestTaskManager(t)

	task, created, err := m.Submit(SubmitTaskInput{
		IdempotencyKey: "retry-success",
		Payload:        "retry-demo",
		FailTimes:      2,
		MaxRetries:     3,
		TimeoutMS:      5000,
	})
	if err != nil {
		t.Fatalf("提交任务失败: %v", err)
	}
	if !created {
		t.Fatal("首次提交应创建新任务")
	}

	final := waitTaskTerminal(t, m, task.ID)
	if final.Status != TaskSucceeded {
		t.Fatalf("期望任务成功，实际状态 %s，错误 %s", final.Status, final.LastError)
	}
	if final.Attempts != 3 {
		t.Fatalf("期望执行 3 次，实际 %d 次", final.Attempts)
	}
	if final.LastError != "" {
		t.Fatalf("成功任务不应保留最后错误，实际 %q", final.LastError)
	}
}

func TestTaskTimeout(t *testing.T) {
	m := newTestTaskManager(t)

	task, _, err := m.Submit(SubmitTaskInput{
		IdempotencyKey: "timeout-demo",
		Payload:        "slow-work",
		WorkMS:         1000,
		TimeoutMS:      50,
		MaxRetries:     2,
	})
	if err != nil {
		t.Fatalf("提交任务失败: %v", err)
	}

	final := waitTaskTerminal(t, m, task.ID)
	if final.Status != TaskFailed {
		t.Fatalf("期望任务失败，实际状态 %s", final.Status)
	}
	if !strings.Contains(final.LastError, "超时") {
		t.Fatalf("期望错误包含超时，实际 %q", final.LastError)
	}
	if final.Attempts != 1 {
		t.Fatalf("超时后不应继续重试，实际执行 %d 次", final.Attempts)
	}
}

func TestCancelRunningTask(t *testing.T) {
	m := newTestTaskManager(t)

	task, _, err := m.Submit(SubmitTaskInput{
		IdempotencyKey: "cancel-demo",
		Payload:        "long-work",
		WorkMS:         5000,
		TimeoutMS:      10000,
	})
	if err != nil {
		t.Fatalf("提交任务失败: %v", err)
	}

	waitTaskRunning(t, m, task.ID)
	if _, err := m.Cancel(task.ID); err != nil {
		t.Fatalf("取消任务失败: %v", err)
	}

	final := waitTaskTerminal(t, m, task.ID)
	if final.Status != TaskCanceled {
		t.Fatalf("期望任务已取消，实际状态 %s", final.Status)
	}
}

func TestSubmitSameIdempotencyKeyReturnsExistingTask(t *testing.T) {
	m := newTestTaskManager(t)
	input := SubmitTaskInput{
		IdempotencyKey: "same-key",
		Payload:        "idempotent-demo",
		TimeoutMS:      5000,
	}

	first, created, err := m.Submit(input)
	if err != nil {
		t.Fatalf("首次提交失败: %v", err)
	}
	if !created {
		t.Fatal("首次提交应创建新任务")
	}

	second, created, err := m.Submit(input)
	if err != nil {
		t.Fatalf("重复提交失败: %v", err)
	}
	if created {
		t.Fatal("相同幂等键不应创建新任务")
	}
	if second.ID != first.ID {
		t.Fatalf("期望返回任务 %s，实际 %s", first.ID, second.ID)
	}

	waitTaskTerminal(t, m, first.ID)

	third, created, err := m.Submit(input)
	if err != nil {
		t.Fatalf("任务结束后重复提交失败: %v", err)
	}
	if created || third.ID != first.ID {
		t.Fatal("任务结束后相同幂等键仍应返回原任务")
	}

	final, err := m.Get(first.ID)
	if err != nil {
		t.Fatalf("查询任务失败: %v", err)
	}
	if final.Status != TaskSucceeded {
		t.Fatalf("期望任务成功，实际状态 %s", final.Status)
	}
	if final.Attempts != 1 {
		t.Fatalf("重复提交不应增加执行次数，实际 %d 次", final.Attempts)
	}
}
