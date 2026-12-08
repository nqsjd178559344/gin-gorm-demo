package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type User struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	Name  string `gorm:"size:64;not null" json:"name"`
	Email string `gorm:"size:128;not null" json:"email"`
}

type Article struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	UserID  uint   `gorm:"not null;index" json:"user_id"`
	Title   string `gorm:"size:128;not null" json:"title"`
	Content string `gorm:"type:text;not null" json:"content"`
	User    User   `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"user"`
}

type Profile struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	UserID       uint   `gorm:"not null;uniqueIndex" json:"user_id"`
	Introduction string `gorm:"size:255" json:"introduction"`
}

var db *gorm.DB

func main() {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		log.Fatalf("请先设置 MYSQL_DSN")
	}
	var err error
	db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("数据库连接失败: %v", err)
	}
	if err := db.AutoMigrate(&User{}, &Article{}, &Profile{}); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	taskManager := NewTaskManager(3)
	defer taskManager.Stop()

	r := gin.Default()
	r.POST("/users", createUser)
	r.POST("/users/with-profile", createUserWithProfile)
	r.GET("/users", listUsers)
	r.GET("/users/:id", getUserByID)
	r.PUT("/users/:id", updateUserByID)
	r.DELETE("/users/:id", deleteUserByID)

	r.POST("/articles", createArticle)
	r.GET("/articles", listArticles)
	r.GET("/articles/:id", getArticleByID)
	r.PUT("/articles/:id", updateArticleByID)
	r.DELETE("/articles/:id", deleteArticleByID)

	registerTaskRoutes(r, taskManager)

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
		log.Printf("创建用户失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, user)
}

func createUserWithProfile(c *gin.Context) {
	var req struct {
		Name            string `json:"name" binding:"required"`
		Email           string `json:"email" binding:"required,email"`
		Introduction    string `json:"introduction" binding:"max=255"`
		SimulateFailure bool   `json:"simulate_failure"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user := User{
		Name:  req.Name,
		Email: req.Email,
	}
	profile := Profile{Introduction: req.Introduction}

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}

		profile.UserID = user.ID
		if err := tx.Create(&profile).Error; err != nil {
			return err
		}

		// 仅用于演示：返回 error 后，事务会回滚前面的写入。
		if req.SimulateFailure {
			return errors.New("模拟后续处理失败")
		}
		return nil
	})
	if err != nil {
		log.Printf("创建用户及资料失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建用户失败"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"user":    user,
		"profile": profile,
	})
}

func listUsers(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "page 必须是正整数"})
		return
	}

	size, err := strconv.Atoi(c.DefaultQuery("size", "10"))
	if err != nil || size < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "size 必须是正整数"})
		return
	}
	if size > 100 {
		size = 100
	}

	name := c.Query("name")
	countQuery := db.Model(&User{})
	listQuery := db.Model(&User{})
	if name != "" {
		countQuery = countQuery.Where("name LIKE ?", "%"+name+"%")
		listQuery = listQuery.Where("name LIKE ?", "%"+name+"%")
	}

	var total int64
	if err := countQuery.Count(&total).Error; err != nil {
		log.Printf("统计用户总数失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}

	users := make([]User, 0)
	offset := (page - 1) * size
	if err := listQuery.
		Order("id DESC").
		Offset(offset).
		Limit(size).
		Find(&users).Error; err != nil {
		log.Printf("查询用户列表失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"list":  users,
		"total": total,
		"page":  page,
		"size":  size,
	})
}

func getUserByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的用户 ID"})
		return
	}

	var user User
	if err := db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		log.Printf("查询用户 %d 失败: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		return
	}

	c.JSON(http.StatusOK, user)
}

func updateUserByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的用户 ID"})
		return
	}

	var req struct {
		Name  string `json:"name" binding:"required"`
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var user User
	if err := db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		log.Printf("查询用户 %d 失败: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新用户失败"})
		return
	}

	if err := db.Model(&user).Updates(map[string]any{
		"name":  req.Name,
		"email": req.Email,
	}).Error; err != nil {
		log.Printf("更新用户 %d 失败: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新用户失败"})
		return
	}

	user.Name = req.Name
	user.Email = req.Email
	c.JSON(http.StatusOK, user)
}

func deleteUserByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的用户 ID"})
		return
	}

	result := db.Delete(&User{}, id)
	if result.Error != nil {
		log.Printf("删除用户 %d 失败: %v", id, result.Error)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除用户失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "用户删除成功"})
}

func createArticle(c *gin.Context) {
	var req struct {
		UserID  uint   `json:"user_id" binding:"required"`
		Title   string `json:"title" binding:"required,max=128"`
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var user User
	if err := db.First(&user, req.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "作者不存在"})
			return
		}
		log.Printf("查询作者 %d 失败: %v", req.UserID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建文章失败"})
		return
	}

	article := Article{
		UserID:  req.UserID,
		Title:   req.Title,
		Content: req.Content,
	}
	if err := db.Create(&article).Error; err != nil {
		log.Printf("创建文章失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建文章失败"})
		return
	}

	article.User = user
	c.JSON(http.StatusCreated, article)
}

func listArticles(c *gin.Context) {
	query := db.Model(&Article{})
	if userIDStr := c.Query("user_id"); userIDStr != "" {
		userID, err := strconv.ParseUint(userIDStr, 10, 64)
		if err != nil || userID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的用户 ID"})
			return
		}
		query = query.Where("user_id = ?", userID)
	}

	articles := make([]Article, 0)
	if err := query.
		Preload("User").
		Order("id DESC").
		Find(&articles).Error; err != nil {
		log.Printf("查询文章列表失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询文章失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"list": articles})
}

func getArticleByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文章 ID"})
		return
	}

	var article Article
	if err := db.Preload("User").First(&article, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "文章不存在"})
			return
		}
		log.Printf("查询文章 %d 失败: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询文章失败"})
		return
	}

	c.JSON(http.StatusOK, article)
}

func updateArticleByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文章 ID"})
		return
	}

	var req struct {
		Title   string `json:"title" binding:"required,max=128"`
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var article Article
	if err := db.Preload("User").First(&article, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "文章不存在"})
			return
		}
		log.Printf("查询文章 %d 失败: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新文章失败"})
		return
	}

	if err := db.Model(&article).Updates(map[string]any{
		"title":   req.Title,
		"content": req.Content,
	}).Error; err != nil {
		log.Printf("更新文章 %d 失败: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新文章失败"})
		return
	}

	article.Title = req.Title
	article.Content = req.Content
	c.JSON(http.StatusOK, article)
}

func deleteArticleByID(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文章 ID"})
		return
	}

	result := db.Delete(&Article{}, id)
	if result.Error != nil {
		log.Printf("删除文章 %d 失败: %v", id, result.Error)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除文章失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "文章不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "文章删除成功"})
}
