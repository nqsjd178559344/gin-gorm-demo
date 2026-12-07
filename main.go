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
	var users []User
	if err := db.Order("id DESC").Find(&users).Error; err != nil {
		log.Printf("查询用户失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, users)
}
