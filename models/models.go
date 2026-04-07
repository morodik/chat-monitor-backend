package models

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID       uint   `gorm:"primaryKey"`
	Email    string `gorm:"unique"`
	Password string
	Role     string `gorm:"default:'user'"`
}

type ListeningHistory struct {
	gorm.Model
	UserID    uint `gorm:"index"`
	Platform  string
	Nickname  string
	StartedAt time.Time
	EndedAt   *time.Time
	ReportKey string `gorm:"default:''"`
}

type FavoriteChannel struct {
	gorm.Model
	UserID   uint     `json:"userId"`
	Platform string   `json:"Platform" gorm:"not null"`
	Nickname string   `json:"Nickname" gorm:"not null"`
	_        struct{} `gorm:"uniqueIndex:idx_user_platform_nickname,UserID,Platform,Nickname"`
}

type RefreshToken struct {
	ID        uint      `gorm:"primaryKey"`
	UserID    uint      `gorm:"index;not null"`
	Token     string    `gorm:"uniqueIndex;not null"` // сам токен
	ExpiresAt time.Time `gorm:"not null"`
	Revoked   bool      `gorm:"default:false"`
	CreatedAt time.Time
}
