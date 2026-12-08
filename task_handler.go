package main

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type TaskHandler struct {
	manager *TaskManager
}

type createTaskRequest struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required,max=128"`
	Payload        string `json:"payload" binding:"required,max=1024"`
	MaxRetries     int    `json:"max_retries" binding:"gte=0,lte=5"`
	FailTimes      int    `json:"fail_times" binding:"gte=0,lte=5"`
	WorkMS         int64  `json:"work_ms" binding:"gte=0,lte=60000"`
	TimeoutMS      int64  `json:"timeout_ms" binding:"gte=0,lte=60000"`
}

func registerTaskRoutes(r *gin.Engine, manager *TaskManager) {
	h := &TaskHandler{manager: manager}
	r.POST("/tasks", h.createTask)
	r.GET("/tasks/:id", h.getTask)
	r.POST("/tasks/:id/cancel", h.cancelTask)
}

func (h *TaskHandler) createTask(c *gin.Context) {
	var req createTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	task, created, err := h.manager.Submit(SubmitTaskInput{
		IdempotencyKey: req.IdempotencyKey,
		Payload:        req.Payload,
		MaxRetries:     req.MaxRetries,
		FailTimes:      req.FailTimes,
		WorkMS:         req.WorkMS,
		TimeoutMS:      req.TimeoutMS,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidTaskInput):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, ErrTaskManagerStopped):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "提交任务失败"})
		}
		return
	}

	status := http.StatusAccepted
	if !created {
		// 相同幂等键重复提交时返回已有任务，不重复执行。
		status = http.StatusOK
	}
	c.JSON(status, gin.H{"created": created, "task": task})
}

func (h *TaskHandler) getTask(c *gin.Context) {
	task, err := h.manager.Get(c.Param("id"))
	if err != nil {
		if errors.Is(err, ErrTaskNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询任务失败"})
		return
	}

	c.JSON(http.StatusOK, task)
}

func (h *TaskHandler) cancelTask(c *gin.Context) {
	task, err := h.manager.Cancel(c.Param("id"))
	if err != nil {
		switch {
		case errors.Is(err, ErrTaskNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
			return
		case errors.Is(err, ErrTaskFinished):
			c.JSON(http.StatusConflict, gin.H{"error": "任务已经结束，不能取消", "task": task})
			return
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "取消任务失败"})
			return
		}
	}

	c.JSON(http.StatusOK, task)
}
