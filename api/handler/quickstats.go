package handler

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Thống kê theo ngày (giờ Việt Nam) cho trang "Nhận mail nhanh".
var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

type QuickStats struct {
	rdb *redis.Client
}

func NewQuickStats(rdb *redis.Client) *QuickStats { return &QuickStats{rdb: rdb} }

func dayKey(day string) string { return "quickstat:" + day }

// Add cộng dồn một chỉ số (api, received, saved) của ngày hôm nay.
func (s *QuickStats) Add(ctx context.Context, field string, n int) {
	if n <= 0 {
		return
	}
	key := dayKey(time.Now().In(vnZone).Format("2006-01-02"))
	p := s.rdb.Pipeline()
	p.HIncrBy(ctx, key, field, int64(n))
	p.Expire(ctx, key, 7*24*time.Hour)
	_, _ = p.Exec(ctx) // lỗi thống kê không được làm hỏng request
}

// CountAPI đếm số request tới /api và /public/quick.
func (s *QuickStats) CountAPI() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api/") || (strings.HasPrefix(p, "/public/quick/") && p != "/public/quick/stats") {
			s.Add(c.Request.Context(), "api", 1)
		}
		c.Next()
	}
}

// GET /public/quick/stats - 3 ngày gần nhất, ngày mới nhất trước
func (s *QuickStats) Get(c *gin.Context) {
	now := time.Now().In(vnZone)
	days := make([]gin.H, 0, 3)
	for i := 0; i < 3; i++ {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		v, err := s.rdb.HGetAll(c.Request.Context(), dayKey(day)).Result()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tải được thống kê"})
			return
		}
		num := func(k string) int64 { n, _ := strconv.ParseInt(v[k], 10, 64); return n }
		days = append(days, gin.H{"date": day, "api": num("api"), "received": num("received"), "saved": num("saved")})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"days": days})
}
