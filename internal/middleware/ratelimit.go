package middleware

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/redis/go-redis/v9"
)

// One script prevents a crash between creating the counter and setting its TTL.
var countWindow = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {count, redis.call('PTTL', KEYS[1])}`)

func RateLimit(client *redis.Client, scope string, limit int, window time.Duration, trusted []netip.Prefix, log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := fmt.Sprintf("boilerplate:rate:%s:%s", scope, clientIP(r, trusted))
			result, err := countWindow.Run(r.Context(), client, []string{key}, window.Milliseconds()).Int64Slice()
			if err != nil || len(result) != 2 {
				log.WarnContext(r.Context(), "rate limiter unavailable", "request_id", utils.RequestID(r.Context()), "scope", scope)
				utils.WriteError(w, r, log, utils.ErrUnavailable)
				return
			}
			if result[0] > int64(limit) {
				w.Header().Set("Retry-After", strconv.FormatInt(max(1, (result[1]+999)/1000), 10))
				utils.WriteError(w, r, log, &utils.Problem{Status: 429, Code: "rate_limited", Message: "too many requests"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	current, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	current = current.Unmap()
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		trustedHop := false
		for _, prefix := range trusted {
			if prefix.Contains(current) {
				trustedHop = true
				break
			}
		}
		if !trustedHop {
			break
		}
		previous, err := netip.ParseAddr(strings.TrimSpace(forwarded[i]))
		if err != nil || previous.Zone() != "" {
			break
		}
		current = previous.Unmap()
	}
	return current.String()
}
