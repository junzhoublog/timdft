package mcp

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 前置失败审计。
//
// 鉴权失败（401）、Origin/Host 拒绝（403）、未知工具名等失败发生在工具处理器
// 之前，原先完全不落审计——这类故障事后无法诊断（实测遇到过：外接客户端报
// 「命令执行失败」，而审计日志零条，无法区分端点未运行、令牌失效还是 URL 配错）。
// 这里补上记录，使失败原因可回溯。
//
// 安全约束：**绝不记录令牌明文或哈希**，只记录已解析出的客户端名，未鉴权时记
// "unauthenticated"；令牌缺失与令牌无效分开描述，便于区分配置错误与令牌轮换。

// auditRejection records a request that never reached a tool handler.
func (s *Server) auditRejection(ctx context.Context, tool, reason string) {
	if s.env.Audit == nil {
		return
	}
	client := "unauthenticated"
	if ctx != nil {
		if name, _ := ctx.Value(tokenNameContextKey{}).(string); name != "" {
			client = name
		}
	}
	s.env.Audit(AuditEntry{
		Time:  time.Now().Format(time.RFC3339),
		Token: client,
		Tool:  tool,
		Error: reason,
	})
}

// statusRecorder captures the response status without buffering the body, so
// SSE streaming is unaffected. Flush and Unwrap are forwarded because the
// streamable transport relies on them.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// auditHTTPRejections records transport-level rejections produced by the SDK
// handler (e.g. its Host/localhost protection returning 403). Tool-level errors
// travel as HTTP 200 with IsError in the JSON-RPC body and are audited by the
// tool wrappers instead, so this does not double-record them.
func (s *Server) auditHTTPRejections(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status >= 400 {
			s.auditRejection(r.Context(), "(http)", fmt.Sprintf(
				"HTTP %d on %s %s from %s: rejected before any tool handler",
				rec.status, r.Method, r.URL.Path, r.RemoteAddr))
		}
	})
}

// auditUnknownToolMiddleware records a tools/call for a name that is not
// registered in the current execution mode. The SDK still produces the error;
// this only makes the cause visible in the audit trail.
func (s *Server) auditUnknownToolMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok && p != nil {
				s.argMu.RLock()
				known := s.toolNames[p.Name]
				s.argMu.RUnlock()
				if !known {
					s.auditRejection(ctx, p.Name, fmt.Sprintf(
						"unknown tool %q: not registered in the current execution mode", p.Name))
				}
			}
		}
		return next(ctx, method, req)
	}
}
