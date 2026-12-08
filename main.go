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
	// if err := db.AutoMigrate(&User{}); err != nil {
	// 	log.Fatalf("数据库迁移失败: %v", err)
	// }
	r := gin.Default()
	r.POST("/users", createUser)
	r.GET("/users", listUsers)
	r.GET("/users/:id", getUserByID)
	r.PUT("/users/:id", updateUserByID)
	r.DELETE("/users/:id", deleteUserByID)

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
