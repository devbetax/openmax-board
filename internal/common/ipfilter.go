package common

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
)

// IPFilter — фильтр IP-адресов.
// Пустой список = разрешены все.
type IPFilter struct {
	allowed []net.IPNet  // парсим всё в CIDR — отдельные IP становятся /32 или /128
	exact   map[string]struct{}
	logger  *log.Logger
}

// NewIPFilter — создать фильтр из списка строк.
// Поддерживает:
//   - отдельные IP: "127.0.0.1", "::1"
//   - CIDR: "192.168.1.0/24", "10.0.0.0/8"
//   - пустой список = всё разрешено
func NewIPFilter(entries []string) *IPFilter {
	f := &IPFilter{
		exact:  make(map[string]struct{}),
		logger: log.Default(),
	}

	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		// Пробуем как CIDR
		if strings.Contains(entry, "/") {
			_, ipnet, err := net.ParseCIDR(entry)
			if err != nil {
				f.logger.Printf("IPFilter: invalid CIDR %q: %v", entry, err)
				continue
			}
			f.allowed = append(f.allowed, *ipnet)
			continue
		}

		// Пробуем как отдельный IP
		ip := net.ParseIP(entry)
		if ip == nil {
			f.logger.Printf("IPFilter: invalid IP %q", entry)
			continue
		}
		f.exact[ip.String()] = struct{}{}
	}

	if len(f.allowed) == 0 && len(f.exact) == 0 {
		f.logger.Printf("IPFilter: no entries, all IPs allowed")
	} else {
		f.logger.Printf("IPFilter: %d CIDR + %d exact entries", len(f.allowed), len(f.exact))
	}

	return f
}

// Allowed — пропустить ли IP.
func (f *IPFilter) Allowed(ipStr string) bool {
	// Пустой фильтр = всё разрешено
	if len(f.allowed) == 0 && len(f.exact) == 0 {
		return true
	}

	ip := net.ParseIP(ipStr)
	if ip == nil {
		f.logger.Printf("IPFilter: cannot parse IP %q", ipStr)
		return false
	}

	// Нормализовать: для IPv4-mapped IPv6 (::ffff:127.0.0.1) → 127.0.0.1
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}

	// Проверяем exact
	if _, ok := f.exact[ip.String()]; ok {
		return true
	}

	// Проверяем CIDR
	for _, n := range f.allowed {
		if n.Contains(ip) {
			return true
		}
	}

	return false
}

// AllowedConn — удобная обёртка для net.Conn.
func (f *IPFilter) AllowedConn(conn net.Conn) bool {
	host := RemoteHost(conn.RemoteAddr())
	return f.Allowed(host)
}

// RemoteHost — извлечь IP из net.Addr.
func RemoteHost(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	if tcpAddr, ok := addr.(*net.TCPAddr); ok {
		return tcpAddr.IP.String()
	}
	// fallback: "ip:port" → "ip"
	host, _, err := net.SplitHostPort(addr.String())
	if err == nil {
		return host
	}
	return addr.String()
}

// ClientIP — извлечь реальный IP клиента.
// Учитывает X-Forwarded-For и X-Real-IP (если trustProxy = true).
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			// Берём первый адрес (ближайший к клиенту)
			if idx := strings.Index(xff, ","); idx > 0 {
				xff = xff[:idx]
			}
			return strings.TrimSpace(xff)
		}
		if xri := r.Header.Get("X-Real-IP"); xri != "" {
			return strings.TrimSpace(xri)
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// String — для логов.
func (f *IPFilter) String() string {
	if len(f.allowed) == 0 && len(f.exact) == 0 {
		return "(all allowed)"
	}
	parts := make([]string, 0, len(f.allowed)+len(f.exact))
	for _, n := range f.allowed {
		parts = append(parts, n.String())
	}
	for ip := range f.exact {
		parts = append(parts, ip)
	}
	return fmt.Sprintf("[%s]", strings.Join(parts, ", "))
}