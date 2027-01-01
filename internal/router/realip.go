package router

import (
	"net"
	"net/http"
	"strings"
)

// trustedProxyRealIP جایگزین chimw.RealIP است.
//
// رفتار استقرار پروژه: Caddy تنها لبهٔ عمومی است و /api/v1 را به
// rekar-api می‌فرستد (deploy/edge/conf.d/rekar.caddy). Caddy در
// reverse_proxy آی‌پی واقعی مشتری را به انتهای X-Forwarded-For اضافه
// می‌کند و X-Real-IP را خودش نمی‌گذارد؛ پس:
//   - X-Real-IP هرگز معتبر نیست (مشتری می‌تواند جعلش کند و Caddy
//     عبورش می‌دهد) و حذف می‌شود.
//   - از X-Forwarded-For فقط آخرین ورودی معتبر است (همانی که Caddy
//     اضافه کرده)؛ ورودی‌های قبلی را خود مشتری فرستاده است.
//   - هدر forwarded فقط وقتی خوانده می‌شود که همتای TCP یک پروکسی
//     مورداعتماد در شبکهٔ داخلی باشد (loopback/خصوصی/پیوند-محلی،
//     مثل کانتینر Caddy). اگر کسی مستقیم به پورت منتشرشدهٔ بک‌اند
//     وصل شود، هدرهایش نادیده گرفته و آی‌پی خودش مبنا می‌شود.
//
// در پایان X-Forwarded-For به یک مقدار (آی‌پی مشتری) بازنویسی می‌شود
// تا مصرف‌کننده‌های پایین‌دستی هم مقدار جعلی نبینند.
func trustedProxyRealIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer := peerIP(r.RemoteAddr)
		client := peer
		if peer != nil && isTrustedProxy(peer) {
			if forwarded := lastForwardedFor(r.Header.Get("X-Forwarded-For")); forwarded != nil {
				client = forwarded
			}
		}
		if client != nil {
			r.RemoteAddr = client.String()
			r.Header.Set("X-Forwarded-For", client.String())
		} else {
			r.Header.Del("X-Forwarded-For")
		}
		r.Header.Del("X-Real-IP")
		next.ServeHTTP(w, r)
	})
}

func peerIP(remoteAddr string) net.IP {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return net.ParseIP(host)
	}
	return net.ParseIP(strings.TrimSpace(remoteAddr))
}

func isTrustedProxy(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// lastForwardedFor آخرین ورودی X-Forwarded-For را برمی‌گرداند؛
// اگر ورودی آخر آی‌پی معتبر نباشد، کل هدر نادیده گرفته می‌شود.
func lastForwardedFor(header string) net.IP {
	if strings.TrimSpace(header) == "" {
		return nil
	}
	parts := strings.Split(header, ",")
	return net.ParseIP(strings.TrimSpace(parts[len(parts)-1]))
}
